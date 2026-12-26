"""Speech session control plane on PostgreSQL (schema `interpreter`).

Parameterized SQL only (asyncpg). State changes are compare-and-set on
`version`; the worker lease is fenced (`lease_fence`), so a worker that lost
its lease can no longer move a session.

The only interpolated SQL text is the module constant column list; every value
is a bind parameter.
"""
# ruff: noqa: S608

from __future__ import annotations

import uuid
from dataclasses import dataclass
from datetime import datetime
from typing import Any

import asyncpg

from glitch_ai.ids import uuid7
from interpreter.domain.session import POLICY_VERSION, Decision, Status

_COLS = (
    "id, channel_id, community_id, room_name, requested_by, status, policy_version, capture_epoch, "
    "worker_id, lease_fence, lease_expires_at, end_reason, started_at, ended_at, created_at, version"
)
_S_COLS = ", ".join("s." + name.strip() for name in _COLS.split(","))


@dataclass(frozen=True)
class SessionRow:
    id: str
    channel_id: str
    community_id: str
    room_name: str
    requested_by: str
    status: Status
    policy_version: int
    capture_epoch: int
    worker_id: str | None
    lease_fence: int
    lease_expires_at: datetime | None
    end_reason: str | None
    started_at: datetime | None
    ended_at: datetime | None
    created_at: datetime
    version: int


def _row(r: asyncpg.Record) -> SessionRow:
    return SessionRow(
        id=str(r["id"]),
        channel_id=str(r["channel_id"]),
        community_id=str(r["community_id"]),
        room_name=r["room_name"],
        requested_by=str(r["requested_by"]),
        status=Status(r["status"]),
        policy_version=int(r["policy_version"]),
        capture_epoch=int(r["capture_epoch"]),
        worker_id=r["worker_id"],
        lease_fence=int(r["lease_fence"]),
        lease_expires_at=r["lease_expires_at"],
        end_reason=r["end_reason"],
        started_at=r["started_at"],
        ended_at=r["ended_at"],
        created_at=r["created_at"],
        version=int(r["version"]),
    )


class SessionConflict(Exception):
    """SESSION_CONFLICT: another live session exists or the version moved."""


async def create_pool(dsn: str, *, min_size: int = 1, max_size: int = 8) -> asyncpg.Pool:
    pool = await asyncpg.create_pool(dsn, min_size=min_size, max_size=max_size, command_timeout=5)
    if pool is None:
        raise RuntimeError("could not create the interpreter pool")
    return pool


class SessionStore:
    def __init__(self, pool: asyncpg.Pool) -> None:
        self.pool = pool

    async def ping(self) -> bool:
        try:
            async with self.pool.acquire() as c:
                return bool(await c.fetchval("SELECT 1"))
        except Exception:
            return False

    async def create(
        self, *, channel_id: str, community_id: str, room_name: str, requested_by: str
    ) -> tuple[SessionRow, bool]:
        """New AWAITING_CONSENT session with the requester's own GRANTED
        receipt (asking is consenting), or the existing live one (False)."""
        sid = uuid7()
        async with self.pool.acquire() as c, c.transaction():
            r = await c.fetchrow(
                f"""INSERT INTO interpreter.speech_sessions (id, channel_id, community_id, room_name, requested_by,
                        policy_version)
                    VALUES ($1, $2, $3, $4, $5, $6)
                    ON CONFLICT (channel_id) WHERE status NOT IN ('ENDED', 'FAILED') DO NOTHING
                    RETURNING {_COLS}""",
                uuid.UUID(sid),
                uuid.UUID(channel_id),
                uuid.UUID(community_id),
                room_name,
                uuid.UUID(requested_by),
                POLICY_VERSION,
            )
            if r is None:
                existing = await c.fetchrow(
                    f"""SELECT {_COLS} FROM interpreter.speech_sessions
                        WHERE channel_id = $1 AND status NOT IN ('ENDED', 'FAILED')""",
                    uuid.UUID(channel_id),
                )
                if existing is None:
                    raise SessionConflict("live session vanished")
                return _row(existing), False
            await self._decide(c, sid, requested_by, Decision.GRANTED, 1)
            return _row(r), True

    async def get(self, session_id: str) -> SessionRow | None:
        async with self.pool.acquire() as c:
            r = await c.fetchrow(
                f"SELECT {_COLS} FROM interpreter.speech_sessions WHERE id = $1", uuid.UUID(session_id)
            )
        return _row(r) if r else None

    async def live_by_channel(self, channel_id: str) -> SessionRow | None:
        async with self.pool.acquire() as c:
            r = await c.fetchrow(
                f"""SELECT {_COLS} FROM interpreter.speech_sessions
                    WHERE channel_id = $1 AND status NOT IN ('ENDED', 'FAILED')""",
                uuid.UUID(channel_id),
            )
        return _row(r) if r else None

    async def decisions(self, session_id: str) -> dict[str, tuple[Decision, datetime]]:
        async with self.pool.acquire() as c:
            rows = await c.fetch(
                "SELECT user_id, decision, decided_at FROM interpreter.speech_consents WHERE session_id = $1",
                uuid.UUID(session_id),
            )
        return {str(r["user_id"]): (Decision(r["decision"]), r["decided_at"]) for r in rows}

    @staticmethod
    async def _decide(c: Any, session_id: str, user_id: str, decision: Decision, epoch: int) -> None:
        await c.execute(
            """INSERT INTO interpreter.speech_consents (session_id, user_id, decision, policy_version)
               VALUES ($1, $2, $3, $4)
               ON CONFLICT (session_id, user_id)
               DO UPDATE SET decision = EXCLUDED.decision, policy_version = EXCLUDED.policy_version,
                             decided_at = now()""",
            uuid.UUID(session_id),
            uuid.UUID(user_id),
            decision.value,
            POLICY_VERSION,
        )
        await c.execute(
            """INSERT INTO interpreter.speech_consent_events (id, session_id, user_id, decision, policy_version,
                   capture_epoch)
               VALUES ($1, $2, $3, $4, $5, $6)""",
            uuid.UUID(uuid7()),
            uuid.UUID(session_id),
            uuid.UUID(user_id),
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
    ) -> SessionRow | None:
        """CAS on version (and on the lease fence when a worker moves it).
        None when someone else moved the session first."""
        ended = status in (Status.ENDED, Status.FAILED)
        async with self.pool.acquire() as c:
            r = await c.fetchrow(
                f"""UPDATE interpreter.speech_sessions
                    SET status = $3,
                        end_reason = COALESCE($4, end_reason),
                        capture_epoch = capture_epoch + CASE WHEN $5 THEN 1 ELSE 0 END,
                        started_at = CASE WHEN $3 = 'ACTIVE' THEN COALESCE(started_at, now()) ELSE started_at END,
                        ended_at = CASE WHEN $6 THEN now() ELSE NULL END,
                        worker_id = CASE WHEN $6 THEN NULL ELSE worker_id END,
                        lease_expires_at = CASE WHEN $6 THEN NULL ELSE lease_expires_at END,
                        updated_at = now(),
                        version = version + 1
                    WHERE id = $1 AND version = $2 AND ($7::bigint IS NULL OR lease_fence = $7)
                    RETURNING {_COLS}""",
                uuid.UUID(s.id),
                s.version,
                status.value,
                end_reason,
                new_epoch,
                ended,
                fence,
            )
        return _row(r) if r else None

    async def claim(self, worker_id: str, *, lease_s: int, limit: int) -> list[SessionRow]:
        """Take sessions that need a capture worker and have no live lease."""
        if limit <= 0:
            return []
        async with self.pool.acquire() as c:
            rows = await c.fetch(
                f"""UPDATE interpreter.speech_sessions s
                    SET worker_id = $1, lease_fence = s.lease_fence + 1,
                        lease_expires_at = now() + make_interval(secs => $2), updated_at = now()
                    WHERE s.id IN (
                        SELECT id FROM interpreter.speech_sessions
                        WHERE status IN ('STARTING', 'ACTIVE', 'DEGRADED', 'PAUSED_CONSENT', 'STOPPING')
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

    async def renew(self, session_id: str, fence: int, *, lease_s: int) -> SessionRow | None:
        """Extends the lease; None when the fence moved (another worker owns it)."""
        async with self.pool.acquire() as c:
            r = await c.fetchrow(
                f"""UPDATE interpreter.speech_sessions
                    SET lease_expires_at = now() + make_interval(secs => $3)
                    WHERE id = $1 AND lease_fence = $2 AND status NOT IN ('ENDED', 'FAILED')
                    RETURNING {_COLS}""",
                uuid.UUID(session_id),
                fence,
                float(lease_s),
            )
        return _row(r) if r else None

    async def release(self, session_id: str, fence: int) -> None:
        async with self.pool.acquire() as c:
            await c.execute(
                """UPDATE interpreter.speech_sessions SET lease_expires_at = NULL, worker_id = NULL
                   WHERE id = $1 AND lease_fence = $2""",
                uuid.UUID(session_id),
                fence,
            )

    async def live(self) -> list[SessionRow]:
        """Live sessions (the API's housekeeping: sessions nobody captures)."""
        async with self.pool.acquire() as c:
            rows = await c.fetch(
                f"""SELECT {_COLS} FROM interpreter.speech_sessions
                    WHERE status NOT IN ('ENDED', 'FAILED') ORDER BY created_at LIMIT 500"""
            )
        return [_row(r) for r in rows]
