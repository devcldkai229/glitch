"""Voice Memory persistence on PostgreSQL (schema `voice_memory`).

Parameterized SQL only (asyncpg). Session moves are compare-and-set on
`version`; worker writes are fenced on `lease_fence`, so a worker that lost
its lease can no longer move a session or store segments. One business
operation = one transaction on one connection (item changes + their history
+ outbox rows together).

The only interpolated SQL text is the module constant column list; every value
is a bind parameter.
"""
# ruff: noqa: S608

from __future__ import annotations

import json
import uuid
from collections.abc import Sequence
from dataclasses import dataclass
from datetime import datetime
from typing import Any

import asyncpg

from glitch_ai.ids import uuid7
from voice_memory.domain.memory import Interval, Item, Kind, fold
from voice_memory.domain.session import POLICY_VERSION, RETENTION_DAYS, Decision, Status

_COLS = (
    "id, channel_id, community_id, room_name, requested_by, title, status, policy_version, capture_epoch, "
    "worker_id, lease_fence, lease_expires_at, end_reason, visibility, published_by, published_at, started_at, "
    "capture_ended_at, finalized_at, retain_until, created_at, version"
)
_S_COLS = ", ".join("s." + name.strip() for name in _COLS.split(","))
_ITEM_COLS = (
    "id, kind, item_key, state, statement, evidence, first_ms, last_ms, assignee_id, due_phrase, supersedes_id, "
    "version, confirmed_by, done_at"
)
_LIVE = "('AWAITING_CONSENT', 'STARTING', 'ACTIVE', 'PAUSED_CONSENT', 'DEGRADED')"


def _u(v: str) -> uuid.UUID:
    return uuid.UUID(v)


def _one(r: asyncpg.Record | None) -> asyncpg.Record:
    """An aggregate query always returns one row."""
    if r is None:
        raise RuntimeError("aggregate returned no row")
    return r


@dataclass(frozen=True)
class SessionRow:
    id: str
    channel_id: str
    community_id: str
    room_name: str
    requested_by: str
    title: str | None
    status: Status
    policy_version: int
    capture_epoch: int
    worker_id: str | None
    lease_fence: int
    lease_expires_at: datetime | None
    end_reason: str | None
    visibility: str
    published_by: str | None
    published_at: datetime | None
    started_at: datetime | None
    capture_ended_at: datetime | None
    finalized_at: datetime | None
    retain_until: datetime | None
    created_at: datetime
    version: int


def _row(r: asyncpg.Record) -> SessionRow:
    return SessionRow(
        id=str(r["id"]),
        channel_id=str(r["channel_id"]),
        community_id=str(r["community_id"]),
        room_name=r["room_name"],
        requested_by=str(r["requested_by"]),
        title=r["title"],
        status=Status(r["status"]),
        policy_version=int(r["policy_version"]),
        capture_epoch=int(r["capture_epoch"]),
        worker_id=r["worker_id"],
        lease_fence=int(r["lease_fence"]),
        lease_expires_at=r["lease_expires_at"],
        end_reason=r["end_reason"],
        visibility=r["visibility"],
        published_by=str(r["published_by"]) if r["published_by"] else None,
        published_at=r["published_at"],
        started_at=r["started_at"],
        capture_ended_at=r["capture_ended_at"],
        finalized_at=r["finalized_at"],
        retain_until=r["retain_until"],
        created_at=r["created_at"],
        version=int(r["version"]),
    )


def _item(r: asyncpg.Record) -> Item:
    return Item(
        id=str(r["id"]),
        kind=Kind(r["kind"]),
        key=r["item_key"],
        state=r["state"],
        statement=r["statement"],
        evidence=tuple(str(e) for e in r["evidence"]),
        first_ms=int(r["first_ms"]),
        last_ms=int(r["last_ms"]),
        assignee_id=str(r["assignee_id"]) if r["assignee_id"] else None,
        due_phrase=r["due_phrase"],
        supersedes_id=str(r["supersedes_id"]) if r["supersedes_id"] else None,
        version=int(r["version"]),
        confirmed=r["confirmed_by"] is not None,
        confirmed_by=str(r["confirmed_by"]) if r["confirmed_by"] else None,
        done=r["done_at"] is not None,
    )


item_from_row = _item  # public row mapper for joined reads (assigned_actions)


@dataclass(frozen=True)
class SegmentRow:
    segment_id: str
    revision: int
    participant_id: str
    start_ms: int
    end_ms: int
    language: str
    text: str
    capture_epoch: int


def _seg(r: asyncpg.Record) -> SegmentRow:
    return SegmentRow(
        segment_id=str(r["segment_id"]),
        revision=int(r["revision"]),
        participant_id=str(r["participant_id"]),
        start_ms=int(r["start_ms"]),
        end_ms=int(r["end_ms"]),
        language=r["language"],
        text=r["text"],
        capture_epoch=int(r["capture_epoch"]),
    )


@dataclass(frozen=True)
class WindowRow:
    id: str
    session_id: str
    seq: int
    start_ms: int
    end_ms: int
    input_digest: str
    status: str
    attempts: int
    notes: str | None
    created_at: datetime


def _win(r: asyncpg.Record) -> WindowRow:
    return WindowRow(
        id=str(r["id"]),
        session_id=str(r["session_id"]),
        seq=int(r["seq"]),
        start_ms=int(r["start_ms"]),
        end_ms=int(r["end_ms"]),
        input_digest=r["input_digest"],
        status=r["status"],
        attempts=int(r["attempts"]),
        notes=r["notes"],
        created_at=r["created_at"],
    )


@dataclass(frozen=True)
class OutboxEvent:
    event_type: str
    community_id: str
    channel_id: str
    payload: dict[str, Any]


class SessionConflict(Exception):
    """SESSION_CONFLICT: another live session exists or the version moved."""


async def create_pool(dsn: str, *, min_size: int = 1, max_size: int = 8) -> asyncpg.Pool:
    pool = await asyncpg.create_pool(dsn, min_size=min_size, max_size=max_size, command_timeout=10)
    if pool is None:
        raise RuntimeError("could not create the voice_memory pool")
    return pool


async def _outbox(c: Any, events: Sequence[OutboxEvent], traceparent: str | None) -> None:
    for e in events:
        await c.execute(
            """INSERT INTO voice_memory.outbox (id, event_type, community_id, channel_id, payload, traceparent)
               VALUES ($1, $2, $3, $4, $5::jsonb, $6)""",
            _u(uuid7()),
            e.event_type,
            _u(e.community_id),
            _u(e.channel_id),
            json.dumps(e.payload),
            traceparent,
        )


class Store:
    def __init__(self, pool: asyncpg.Pool) -> None:
        self.pool = pool

    async def ping(self) -> bool:
        try:
            async with self.pool.acquire() as c:
                return bool(await c.fetchval("SELECT 1"))
        except Exception:
            return False

    # ---- sessions -----------------------------------------------------------
    async def create(
        self, *, channel_id: str, community_id: str, room_name: str, requested_by: str, title: str | None
    ) -> tuple[SessionRow, bool]:
        """New AWAITING_CONSENT session with the requester's own GRANTED
        receipt (asking is consenting), or the existing live one (False)."""
        sid = uuid7()
        async with self.pool.acquire() as c, c.transaction():
            r = await c.fetchrow(
                f"""INSERT INTO voice_memory.sessions (id, channel_id, community_id, room_name, requested_by, title,
                        policy_version)
                    VALUES ($1, $2, $3, $4, $5, $6, $7)
                    ON CONFLICT (channel_id) WHERE status IN {_LIVE} DO NOTHING
                    RETURNING {_COLS}""",
                _u(sid),
                _u(channel_id),
                _u(community_id),
                room_name,
                _u(requested_by),
                title,
                POLICY_VERSION,
            )
            if r is None:
                existing = await c.fetchrow(
                    f"SELECT {_COLS} FROM voice_memory.sessions WHERE channel_id = $1 AND status IN {_LIVE}",
                    _u(channel_id),
                )
                if existing is None:
                    raise SessionConflict("live session vanished")
                return _row(existing), False
            await self._decide(c, sid, requested_by, Decision.GRANTED, 1)
            return _row(r), True

    async def get(self, session_id: str) -> SessionRow | None:
        async with self.pool.acquire() as c:
            r = await c.fetchrow(f"SELECT {_COLS} FROM voice_memory.sessions WHERE id = $1", _u(session_id))
        return _row(r) if r else None

    async def live_by_channel(self, channel_id: str) -> SessionRow | None:
        async with self.pool.acquire() as c:
            r = await c.fetchrow(
                f"SELECT {_COLS} FROM voice_memory.sessions WHERE channel_id = $1 AND status IN {_LIVE}",
                _u(channel_id),
            )
        return _row(r) if r else None

    async def history(self, channel_id: str, *, before: tuple[datetime, str] | None, limit: int) -> list[SessionRow]:
        """Sessions of a channel, newest first (keyset), not deleted."""
        async with self.pool.acquire() as c:
            if before is None:
                rows = await c.fetch(
                    f"""SELECT {_COLS} FROM voice_memory.sessions
                        WHERE channel_id = $1 AND status <> 'DELETED'
                        ORDER BY created_at DESC, id DESC LIMIT $2""",
                    _u(channel_id),
                    limit,
                )
            else:
                rows = await c.fetch(
                    f"""SELECT {_COLS} FROM voice_memory.sessions
                        WHERE channel_id = $1 AND status <> 'DELETED' AND (created_at, id) < ($2, $3)
                        ORDER BY created_at DESC, id DESC LIMIT $4""",
                    _u(channel_id),
                    before[0],
                    _u(before[1]),
                    limit,
                )
        return [_row(r) for r in rows]

    async def decisions(self, session_id: str) -> dict[str, tuple[Decision, datetime]]:
        async with self.pool.acquire() as c:
            rows = await c.fetch(
                "SELECT user_id, decision, decided_at FROM voice_memory.consents WHERE session_id = $1",
                _u(session_id),
            )
        return {str(r["user_id"]): (Decision(r["decision"]), r["decided_at"]) for r in rows}

    @staticmethod
    async def _decide(c: Any, session_id: str, user_id: str, decision: Decision, epoch: int) -> None:
        await c.execute(
            """INSERT INTO voice_memory.consents (session_id, user_id, decision, policy_version)
               VALUES ($1, $2, $3, $4)
               ON CONFLICT (session_id, user_id)
               DO UPDATE SET decision = EXCLUDED.decision, policy_version = EXCLUDED.policy_version,
                             decided_at = now()""",
            _u(session_id),
            _u(user_id),
            decision.value,
            POLICY_VERSION,
        )
        await c.execute(
            """INSERT INTO voice_memory.consent_events (id, session_id, user_id, decision, policy_version,
                   capture_epoch)
               VALUES ($1, $2, $3, $4, $5, $6)""",
            _u(uuid7()),
            _u(session_id),
            _u(user_id),
            decision.value,
            POLICY_VERSION,
            epoch,
        )

    async def decide(self, session_id: str, user_id: str, decision: Decision, epoch: int) -> None:
        async with self.pool.acquire() as c, c.transaction():
            await self._decide(c, session_id, user_id, decision, epoch)

    async def move(
        self,
        s: SessionRow,
        status: Status,
        *,
        end_reason: str | None = None,
        new_epoch: bool = False,
        fence: int | None = None,
        events: Sequence[OutboxEvent] = (),
        traceparent: str | None = None,
    ) -> SessionRow | None:
        """CAS on version (and on the lease fence when a worker moves it).
        None when someone else moved the session first."""
        capture_end = status == Status.FINALIZING
        done = status in (Status.READY, Status.PARTIAL, Status.FAILED)
        async with self.pool.acquire() as c, c.transaction():
            r = await c.fetchrow(
                f"""UPDATE voice_memory.sessions
                    SET status = $3,
                        end_reason = COALESCE(end_reason, $4),
                        capture_epoch = capture_epoch + CASE WHEN $5 THEN 1 ELSE 0 END,
                        started_at = CASE WHEN $3 = 'ACTIVE' THEN COALESCE(started_at, now()) ELSE started_at END,
                        capture_ended_at = CASE WHEN $6 THEN COALESCE(capture_ended_at, now())
                                                ELSE capture_ended_at END,
                        finalized_at = CASE WHEN $7 THEN now() ELSE finalized_at END,
                        retain_until = CASE WHEN $7 THEN now() + make_interval(days => $9) ELSE retain_until END,
                        worker_id = CASE WHEN $7 OR $3 = 'DELETED' THEN NULL ELSE worker_id END,
                        lease_expires_at = CASE WHEN $7 OR $3 = 'DELETED' THEN NULL ELSE lease_expires_at END,
                        updated_at = now(),
                        version = version + 1
                    WHERE id = $1 AND version = $2 AND ($8::bigint IS NULL OR lease_fence = $8)
                    RETURNING {_COLS}""",
                _u(s.id),
                s.version,
                status.value,
                end_reason,
                new_epoch,
                capture_end,
                done,
                fence,
                RETENTION_DAYS,
            )
            if r is not None and events:
                await _outbox(c, events, traceparent)
        return _row(r) if r else None

    async def set_title(self, session_id: str, title: str) -> None:
        """A title from the report for an untitled session (not a lifecycle move)."""
        async with self.pool.acquire() as c:
            await c.execute(
                "UPDATE voice_memory.sessions SET title = $2, updated_at = now() WHERE id = $1 AND title IS NULL",
                _u(session_id),
                title[:120],
            )

    async def publish(
        self, s: SessionRow, user_id: str, *, events: Sequence[OutboxEvent], traceparent: str | None
    ) -> SessionRow | None:
        async with self.pool.acquire() as c, c.transaction():
            r = await c.fetchrow(
                f"""UPDATE voice_memory.sessions
                    SET visibility = 'CHANNEL', published_by = $3, published_at = now(), updated_at = now(),
                        version = version + 1
                    WHERE id = $1 AND version = $2 AND status IN ('READY', 'PARTIAL') AND visibility = 'PRIVATE'
                    RETURNING {_COLS}""",
                _u(s.id),
                s.version,
                _u(user_id),
            )
            if r is not None:
                await _outbox(c, events, traceparent)
        return _row(r) if r else None

    async def claim(self, worker_id: str, *, lease_s: int, limit: int) -> list[SessionRow]:
        """Sessions that need a worker (capture, finalize, purge) with no live lease."""
        if limit <= 0:
            return []
        async with self.pool.acquire() as c:
            rows = await c.fetch(
                f"""UPDATE voice_memory.sessions s
                    SET worker_id = $1, lease_fence = s.lease_fence + 1,
                        lease_expires_at = now() + make_interval(secs => $2), updated_at = now()
                    WHERE s.id IN (
                        SELECT id FROM voice_memory.sessions
                        WHERE status IN ('STARTING', 'ACTIVE', 'PAUSED_CONSENT', 'DEGRADED', 'FINALIZING', 'DELETING')
                          AND (lease_expires_at IS NULL OR lease_expires_at < now())
                        ORDER BY lease_expires_at NULLS FIRST
                        LIMIT $3
                        FOR UPDATE SKIP LOCKED)
                    RETURNING {_S_COLS}""",
                worker_id,
                float(lease_s),
                limit,
            )
        return [_row(r) for r in rows]

    async def hold(self, session_id: str, holder: str, *, lease_s: int) -> SessionRow | None:
        """Take the lease of one session (operator replay), fencing out workers."""
        async with self.pool.acquire() as c:
            r = await c.fetchrow(
                f"""UPDATE voice_memory.sessions
                    SET worker_id = $2, lease_fence = lease_fence + 1,
                        lease_expires_at = now() + make_interval(secs => $3), updated_at = now()
                    WHERE id = $1 RETURNING {_COLS}""",
                _u(session_id),
                holder,
                float(lease_s),
            )
        return _row(r) if r else None

    async def renew(self, session_id: str, fence: int, *, lease_s: int) -> SessionRow | None:
        async with self.pool.acquire() as c:
            r = await c.fetchrow(
                f"""UPDATE voice_memory.sessions SET lease_expires_at = now() + make_interval(secs => $3)
                    WHERE id = $1 AND lease_fence = $2
                      AND status IN ('STARTING', 'ACTIVE', 'PAUSED_CONSENT', 'DEGRADED', 'FINALIZING', 'DELETING')
                    RETURNING {_COLS}""",
                _u(session_id),
                fence,
                float(lease_s),
            )
        return _row(r) if r else None

    async def release(self, session_id: str, fence: int) -> None:
        async with self.pool.acquire() as c:
            await c.execute(
                """UPDATE voice_memory.sessions SET lease_expires_at = NULL, worker_id = NULL
                   WHERE id = $1 AND lease_fence = $2""",
                _u(session_id),
                fence,
            )

    async def unheld_live(self) -> list[SessionRow]:
        """Live sessions no worker holds (awaiting consent or lease expired)."""
        async with self.pool.acquire() as c:
            rows = await c.fetch(
                f"""SELECT {_COLS} FROM voice_memory.sessions
                    WHERE status IN {_LIVE} AND (lease_expires_at IS NULL OR lease_expires_at < now())
                    ORDER BY created_at LIMIT 200"""
            )
        return [_row(r) for r in rows]

    async def expired(self, limit: int = 20) -> list[SessionRow]:
        """Finished sessions past their retention date (purge sweep)."""
        async with self.pool.acquire() as c:
            rows = await c.fetch(
                f"""SELECT {_COLS} FROM voice_memory.sessions
                    WHERE status IN ('READY', 'PARTIAL', 'FAILED') AND retain_until < now()
                    ORDER BY retain_until LIMIT $1""",
                limit,
            )
        return [_row(r) for r in rows]

    # ---- presence -----------------------------------------------------------
    async def sync_presence(self, session_id: str, present: frozenset[str], at_ms: int) -> None:
        """Open intervals for who is capturable now, close the others."""
        async with self.pool.acquire() as c, c.transaction():
            open_rows = await c.fetch(
                "SELECT user_id FROM voice_memory.presence WHERE session_id = $1 AND to_ms IS NULL",
                _u(session_id),
            )
            opened = {str(r["user_id"]) for r in open_rows}
            for u in opened - present:
                await c.execute(
                    """UPDATE voice_memory.presence SET to_ms = GREATEST(from_ms, $3)
                       WHERE session_id = $1 AND user_id = $2 AND to_ms IS NULL""",
                    _u(session_id),
                    _u(u),
                    at_ms,
                )
            for u in present - opened:
                await c.execute(
                    """INSERT INTO voice_memory.presence (id, session_id, user_id, from_ms)
                       VALUES ($1, $2, $3, $4) ON CONFLICT DO NOTHING""",
                    _u(uuid7()),
                    _u(session_id),
                    _u(u),
                    at_ms,
                )

    async def presence(self, session_id: str, user_id: str | None = None) -> dict[str, list[Interval]]:
        async with self.pool.acquire() as c:
            if user_id is None:
                rows = await c.fetch(
                    "SELECT user_id, from_ms, to_ms FROM voice_memory.presence WHERE session_id = $1",
                    _u(session_id),
                )
            else:
                rows = await c.fetch(
                    """SELECT user_id, from_ms, to_ms FROM voice_memory.presence
                       WHERE session_id = $1 AND user_id = $2""",
                    _u(session_id),
                    _u(user_id),
                )
        out: dict[str, list[Interval]] = {}
        for r in rows:
            to = r["to_ms"]
            out.setdefault(str(r["user_id"]), []).append(
                Interval(int(r["from_ms"]), int(to) if to is not None else None)
            )
        return out

    async def participants(self, session_id: str) -> list[str]:
        """Everyone who was ever capturable in the session (consent GRANTED and
        present), in order of first presence: speaker labels S1, S2... stay
        stable when someone joins later."""
        async with self.pool.acquire() as c:
            rows = await c.fetch(
                """SELECT user_id FROM voice_memory.presence WHERE session_id = $1
                   GROUP BY user_id ORDER BY min(from_ms), user_id""",
                _u(session_id),
            )
        return [str(r["user_id"]) for r in rows]

    # ---- transcript -----------------------------------------------------------
    async def add_segment(
        self,
        session_id: str,
        fence: int,
        *,
        segment_id: str,
        participant_id: str,
        track_sid: str,
        track_epoch: int,
        capture_epoch: int,
        start_ms: int,
        end_ms: int,
        language: str,
        text: str,
        model_ref: str,
    ) -> bool:
        """Durable commit of a final segment, fenced: a worker that lost the
        lease, or a stale capture epoch, writes nothing. Idempotent."""
        async with self.pool.acquire() as c:
            r = await c.fetchval(
                """INSERT INTO voice_memory.segments (session_id, segment_id, revision, participant_id, track_sid,
                       track_epoch, capture_epoch, start_ms, end_ms, language, text, search_text, model_ref)
                   SELECT $1, $2, 1, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12
                   FROM voice_memory.sessions s
                   WHERE s.id = $1 AND s.lease_fence = $13 AND s.capture_epoch = $6
                     AND s.status IN ('ACTIVE', 'DEGRADED')
                   ON CONFLICT (session_id, segment_id, revision) DO NOTHING
                   RETURNING 1""",
                _u(session_id),
                _u(segment_id),
                _u(participant_id),
                track_sid,
                track_epoch,
                capture_epoch,
                start_ms,
                end_ms,
                language,
                text,
                fold(text),
                model_ref,
                fence,
            )
        return r is not None

    async def add_gap(
        self, session_id: str, *, start_ms: int, end_ms: int, reason: str, participant_id: str | None = None
    ) -> None:
        async with self.pool.acquire() as c:
            await c.execute(
                """INSERT INTO voice_memory.gaps (id, session_id, participant_id, start_ms, end_ms, reason)
                   VALUES ($1, $2, $3, $4, $5, $6)""",
                _u(uuid7()),
                _u(session_id),
                _u(participant_id) if participant_id else None,
                max(0, start_ms),
                max(0, end_ms, start_ms),
                reason,
            )

    async def segments(
        self, session_id: str, *, from_ms: int = 0, to_ms: int | None = None, limit: int = 5000
    ) -> list[SegmentRow]:
        async with self.pool.acquire() as c:
            rows = await c.fetch(
                """SELECT segment_id, revision, participant_id, start_ms, end_ms, language, text, capture_epoch
                   FROM voice_memory.segments
                   WHERE session_id = $1 AND is_current AND start_ms >= $2 AND ($3::bigint IS NULL OR start_ms < $3)
                   ORDER BY start_ms, segment_id LIMIT $4""",
                _u(session_id),
                from_ms,
                to_ms,
                limit,
            )
        return [_seg(r) for r in rows]

    async def segments_by_id(self, session_id: str, ids: Sequence[str]) -> list[SegmentRow]:
        if not ids:
            return []
        async with self.pool.acquire() as c:
            rows = await c.fetch(
                """SELECT segment_id, revision, participant_id, start_ms, end_ms, language, text, capture_epoch
                   FROM voice_memory.segments
                   WHERE session_id = $1 AND is_current AND segment_id = ANY($2::uuid[])
                   ORDER BY start_ms""",
                _u(session_id),
                [_u(i) for i in ids],
            )
        return [_seg(r) for r in rows]

    async def search(self, session_id: str, query: str, *, limit: int = 12) -> list[SegmentRow]:
        """Full-text match on the accent-folded transcript (OR of the query words)."""
        words = [w for w in fold(query).replace("'", " ").split() if len(w) > 1][:12]
        if not words:
            return []
        q = " | ".join(words)
        async with self.pool.acquire() as c:
            rows = await c.fetch(
                """SELECT segment_id, revision, participant_id, start_ms, end_ms, language, text, capture_epoch
                   FROM voice_memory.segments
                   WHERE session_id = $1 AND is_current AND search_tsv @@ to_tsquery('simple', $2)
                   ORDER BY ts_rank(search_tsv, to_tsquery('simple', $2)) DESC, start_ms LIMIT $3""",
                _u(session_id),
                q,
                limit,
            )
        return [_seg(r) for r in rows]

    async def coverage(self, session_id: str) -> dict[str, Any]:
        async with self.pool.acquire() as c:
            seg = _one(
                await c.fetchrow(
                    """SELECT count(*) AS n, COALESCE(min(start_ms), 0) AS first_ms,
                              COALESCE(max(end_ms), 0) AS last_ms,
                          COALESCE(sum(end_ms - start_ms), 0) AS speech_ms
                   FROM voice_memory.segments WHERE session_id = $1 AND is_current""",
                    _u(session_id),
                )
            )
            gaps = await c.fetch(
                """SELECT reason, count(*) AS n, sum(end_ms - start_ms) AS ms
                   FROM voice_memory.gaps WHERE session_id = $1 GROUP BY reason""",
                _u(session_id),
            )
        return {
            "segments": int(seg["n"]),
            "first_ms": int(seg["first_ms"]),
            "last_ms": int(seg["last_ms"]),
            "speech_ms": int(seg["speech_ms"]),
            "gaps": {r["reason"]: {"count": int(r["n"]), "ms": int(r["ms"] or 0)} for r in gaps},
        }

    async def gaps(self, session_id: str) -> list[dict[str, Any]]:
        async with self.pool.acquire() as c:
            rows = await c.fetch(
                """SELECT participant_id, start_ms, end_ms, reason FROM voice_memory.gaps
                   WHERE session_id = $1 ORDER BY start_ms LIMIT 500""",
                _u(session_id),
            )
        return [
            {
                "participant_id": str(r["participant_id"]) if r["participant_id"] else None,
                "start_ms": int(r["start_ms"]),
                "end_ms": int(r["end_ms"]),
                "reason": r["reason"],
            }
            for r in rows
        ]

    # ---- analysis windows -------------------------------------------------------
    async def last_window_end(self, session_id: str) -> tuple[int, int]:
        """(next seq, end_ms of the last sealed window)."""
        async with self.pool.acquire() as c:
            r = _one(
                await c.fetchrow(
                    "SELECT COALESCE(max(seq), 0) AS seq, COALESCE(max(end_ms), 0) AS end_ms "
                    "FROM voice_memory.windows WHERE session_id = $1",
                    _u(session_id),
                )
            )
        return int(r["seq"]) + 1, int(r["end_ms"])

    async def seal_window(
        self, session_id: str, *, seq: int, start_ms: int, end_ms: int, digest: str, prompt_version: str
    ) -> WindowRow | None:
        async with self.pool.acquire() as c:
            r = await c.fetchrow(
                """INSERT INTO voice_memory.windows (id, session_id, seq, start_ms, end_ms, input_digest,
                       prompt_version)
                   VALUES ($1, $2, $3, $4, $5, $6, $7)
                   ON CONFLICT (session_id, seq) DO NOTHING
                   RETURNING id, session_id, seq, start_ms, end_ms, input_digest, status, attempts, notes,
                             created_at""",
                _u(uuid7()),
                _u(session_id),
                seq,
                start_ms,
                end_ms,
                digest,
                prompt_version,
            )
        return _win(r) if r else None

    async def runnable_windows(self, session_id: str, *, limit: int = 4) -> list[WindowRow]:
        async with self.pool.acquire() as c:
            rows = await c.fetch(
                """SELECT id, session_id, seq, start_ms, end_ms, input_digest, status, attempts, notes, created_at
                   FROM voice_memory.windows
                   WHERE session_id = $1 AND status IN ('QUEUED', 'RUNNING') AND next_attempt_at <= now()
                   ORDER BY seq LIMIT $2""",
                _u(session_id),
                limit,
            )
        return [_win(r) for r in rows]

    async def windows(self, session_id: str) -> list[WindowRow]:
        async with self.pool.acquire() as c:
            rows = await c.fetch(
                """SELECT id, session_id, seq, start_ms, end_ms, input_digest, status, attempts, notes, created_at
                   FROM voice_memory.windows WHERE session_id = $1 ORDER BY seq""",
                _u(session_id),
            )
        return [_win(r) for r in rows]

    async def window_failed(self, window_id: str, *, retry_in_s: float, give_up: bool) -> None:
        async with self.pool.acquire() as c:
            await c.execute(
                """UPDATE voice_memory.windows
                   SET attempts = attempts + 1, status = CASE WHEN $3 THEN 'FAILED' ELSE 'QUEUED' END,
                       next_attempt_at = now() + make_interval(secs => $2), updated_at = now()
                   WHERE id = $1""",
                _u(window_id),
                retry_in_s,
                give_up,
            )

    async def items(self, session_id: str) -> list[Item]:
        async with self.pool.acquire() as c:
            rows = await c.fetch(
                f"SELECT {_ITEM_COLS} FROM voice_memory.items WHERE session_id = $1 ORDER BY kind, first_ms",
                _u(session_id),
            )
        return [_item(r) for r in rows]

    async def item(self, session_id: str, item_id: str) -> Item | None:
        async with self.pool.acquire() as c:
            r = await c.fetchrow(
                f"SELECT {_ITEM_COLS} FROM voice_memory.items WHERE session_id = $1 AND id = $2",
                _u(session_id),
                _u(item_id),
            )
        return _item(r) if r else None

    async def apply_window(
        self,
        session_id: str,
        window: WindowRow,
        changes: Sequence[tuple[Item, bool, str | None]],
        *,
        notes: str,
        model_ref: str,
        rejected: int,
    ) -> bool:
        """One transaction: item upserts (CAS on version for updates), their
        history, and the window marked done. False when an item moved under us
        (the window is retried with fresh state)."""
        async with self.pool.acquire() as c, c.transaction():
            for item, created, from_state in changes:
                if created:
                    await c.execute(
                        """INSERT INTO voice_memory.items (id, session_id, kind, item_key, state, statement, evidence,
                               first_ms, last_ms, assignee_id, due_phrase, supersedes_id)
                           VALUES ($1, $2, $3, $4, $5, $6, $7::uuid[], $8, $9, $10, $11, $12)""",
                        _u(item.id),
                        _u(session_id),
                        item.kind.value,
                        item.key,
                        item.state,
                        item.statement,
                        [_u(e) for e in item.evidence],
                        item.first_ms,
                        item.last_ms,
                        _u(item.assignee_id) if item.assignee_id else None,
                        item.due_phrase,
                        _u(item.supersedes_id) if item.supersedes_id else None,
                    )
                else:
                    done = await c.fetchval(
                        """UPDATE voice_memory.items
                           SET state = $3, statement = $4, evidence = $5::uuid[], first_ms = $6, last_ms = $7,
                               assignee_id = $8, due_phrase = $9, supersedes_id = $10, updated_at = now(),
                               version = $11
                           WHERE id = $1 AND version = $2 RETURNING 1""",
                        _u(item.id),
                        item.version - 1,
                        item.state,
                        item.statement,
                        [_u(e) for e in item.evidence],
                        item.first_ms,
                        item.last_ms,
                        _u(item.assignee_id) if item.assignee_id else None,
                        item.due_phrase,
                        _u(item.supersedes_id) if item.supersedes_id else None,
                        item.version,
                    )
                    if done is None:
                        raise SessionConflict("item moved")
                if created or from_state != item.state:
                    await c.execute(
                        """INSERT INTO voice_memory.item_events (id, item_id, from_state, to_state, window_seq)
                           VALUES ($1, $2, $3, $4, $5)""",
                        _u(uuid7()),
                        _u(item.id),
                        from_state,
                        item.state,
                        window.seq,
                    )
            await c.execute(
                """UPDATE voice_memory.windows
                   SET status = 'SUCCEEDED', notes = $2, model_ref = $3, rejected = $4, attempts = attempts + 1,
                       updated_at = now()
                   WHERE id = $1""",
                _u(window.id),
                notes,
                model_ref,
                rejected,
            )
        return True

    async def confirm_item(
        self,
        session_id: str,
        item_id: str,
        *,
        expected_version: int,
        to_state: str,
        actor_id: str,
        assignee_id: str | None,
        events: Sequence[OutboxEvent],
        traceparent: str | None,
    ) -> Item | None:
        """A person confirms or rejects an item (CAS on version), with history
        and outbox in the same transaction. None on a version conflict."""
        async with self.pool.acquire() as c, c.transaction():
            r = await c.fetchrow(
                f"""UPDATE voice_memory.items
                    SET state = $4, confirmed_by = $5, confirmed_at = now(),
                        assignee_id = COALESCE($6, assignee_id), updated_at = now(), version = version + 1
                    WHERE session_id = $1 AND id = $2 AND version = $3
                    RETURNING {_ITEM_COLS}, (SELECT state FROM voice_memory.items WHERE id = $2) AS old_state""",
                _u(session_id),
                _u(item_id),
                expected_version,
                to_state,
                _u(actor_id),
                _u(assignee_id) if assignee_id else None,
            )
            if r is None:
                return None
            await c.execute(
                """INSERT INTO voice_memory.item_events (id, item_id, from_state, to_state, actor_id)
                   VALUES ($1, $2, $3, $4, $5)""",
                _u(uuid7()),
                _u(item_id),
                r["old_state"],
                to_state,
                _u(actor_id),
            )
            await _outbox(c, events, traceparent)
        return _item(r)

    async def set_done(
        self, session_id: str, item_id: str, *, expected_version: int, actor_id: str, done: bool
    ) -> Item | None:
        """Tick a confirmed action item done or reopen it (CAS on version), with
        history. None on a version conflict or when the item is not trackable."""
        async with self.pool.acquire() as c, c.transaction():
            r = await c.fetchrow(
                f"""UPDATE voice_memory.items
                    SET done_at = CASE WHEN $4 THEN now() END, done_by = CASE WHEN $4 THEN $5::uuid END,
                        updated_at = now(), version = version + 1
                    WHERE session_id = $1 AND id = $2 AND version = $3
                      AND kind = 'ACTION' AND state = 'CONFIRMED'
                    RETURNING {_ITEM_COLS}""",
                _u(session_id),
                _u(item_id),
                expected_version,
                done,
                _u(actor_id),
            )
            if r is None:
                return None
            await c.execute(
                """INSERT INTO voice_memory.item_events (id, item_id, from_state, to_state, actor_id)
                   VALUES ($1, $2, 'CONFIRMED', $3, $4)""",
                _u(uuid7()),
                _u(item_id),
                "DONE" if done else "REOPENED",
                _u(actor_id),
            )
        return _item(r)

    async def assigned_actions(
        self, user_id: str, *, done: bool, limit: int, before: tuple[datetime, str] | None
    ) -> list[asyncpg.Record]:
        """Confirmed action items assigned to a user, newest confirmation first
        (keyset on confirmed_at, id; idx_vm_items_assignee_actions). Sessions
        being deleted are left out; the caller still applies each session's
        access policy."""
        cols = ", ".join(f"i.{c.strip()}" for c in _ITEM_COLS.split(","))
        async with self.pool.acquire() as c:
            return list(
                await c.fetch(
                    f"""SELECT i.session_id, i.confirmed_at, s.channel_id, s.community_id, s.title,
                               s.started_at, {cols}
                        FROM voice_memory.items i
                        JOIN voice_memory.sessions s ON s.id = i.session_id
                        WHERE i.assignee_id = $1 AND i.kind = 'ACTION' AND i.state = 'CONFIRMED'
                          AND (i.done_at IS NOT NULL) = $2
                          AND s.status NOT IN ('DELETING', 'DELETED')
                          AND ($3::timestamptz IS NULL OR (i.confirmed_at, i.id) < ($3, $4::uuid))
                        ORDER BY i.confirmed_at DESC, i.id DESC
                        LIMIT $5""",
                    _u(user_id),
                    done,
                    before[0] if before else None,
                    _u(before[1]) if before else None,
                    limit,
                )
            )

    # ---- artifacts -------------------------------------------------------------
    async def save_artifact(
        self, session_id: str, *, status: str, content: dict[str, Any], model_ref: str | None, prompt_version: str
    ) -> int:
        async with self.pool.acquire() as c:
            rev = await c.fetchval(
                """INSERT INTO voice_memory.artifacts (id, session_id, kind, revision, status, content, model_ref,
                       prompt_version)
                   VALUES ($1, $2, 'REPORT',
                           (SELECT COALESCE(max(revision), 0) + 1 FROM voice_memory.artifacts
                            WHERE session_id = $2 AND kind = 'REPORT'),
                           $3, $4::jsonb, $5, $6)
                   RETURNING revision""",
                _u(uuid7()),
                _u(session_id),
                status,
                json.dumps(content, ensure_ascii=False),
                model_ref,
                prompt_version,
            )
        return int(rev)

    async def report(self, session_id: str) -> dict[str, Any] | None:
        async with self.pool.acquire() as c:
            r = await c.fetchrow(
                """SELECT revision, status, content, model_ref, created_at FROM voice_memory.artifacts
                   WHERE session_id = $1 AND kind = 'REPORT' ORDER BY revision DESC LIMIT 1""",
                _u(session_id),
            )
        if r is None:
            return None
        content = r["content"]
        return {
            "revision": int(r["revision"]),
            "status": r["status"],
            "content": json.loads(content) if isinstance(content, str) else content,
            "model": r["model_ref"],
            "created_at": r["created_at"].isoformat(),
        }

    # ---- purge -------------------------------------------------------------------
    async def purge(self, session_id: str, fence: int) -> bool:
        """Deletes every derived row of a session (consent receipts and the
        session row stay as the audit trail). Fenced."""
        sid = _u(session_id)
        async with self.pool.acquire() as c, c.transaction():
            ok = await c.fetchval(
                "SELECT 1 FROM voice_memory.sessions WHERE id = $1 AND lease_fence = $2 AND status = 'DELETING'",
                sid,
                fence,
            )
            if not ok:
                return False
            await c.execute(
                "DELETE FROM voice_memory.item_events WHERE item_id IN "
                "(SELECT id FROM voice_memory.items WHERE session_id = $1)",
                sid,
            )
            for table in ("items", "artifacts", "windows", "segments", "gaps", "presence"):
                await c.execute(f"DELETE FROM voice_memory.{table} WHERE session_id = $1", sid)
            await c.execute(
                "UPDATE voice_memory.sessions SET title = NULL, updated_at = now() WHERE id = $1",
                sid,
            )
        return True

    # ---- outbox -------------------------------------------------------------------
    async def outbox_batch(self, limit: int = 20) -> list[asyncpg.Record]:
        async with self.pool.acquire() as c:
            return list(
                await c.fetch(
                    """SELECT id, event_type, community_id, channel_id, payload, traceparent, created_at
                       FROM voice_memory.outbox
                       WHERE published_at IS NULL AND next_attempt_at <= now()
                       ORDER BY created_at LIMIT $1""",
                    limit,
                )
            )

    async def outbox_done(self, event_id: uuid.UUID) -> None:
        async with self.pool.acquire() as c:
            await c.execute("UPDATE voice_memory.outbox SET published_at = now() WHERE id = $1", event_id)

    async def outbox_retry(self, event_id: uuid.UUID, retry_in_s: float) -> None:
        async with self.pool.acquire() as c:
            await c.execute(
                """UPDATE voice_memory.outbox SET attempts = attempts + 1,
                       next_attempt_at = now() + make_interval(secs => $2)
                   WHERE id = $1""",
                event_id,
                retry_in_s,
            )

    async def outbox_pending(self) -> int:
        async with self.pool.acquire() as c:
            return int(await c.fetchval("SELECT count(*) FROM voice_memory.outbox WHERE published_at IS NULL"))
