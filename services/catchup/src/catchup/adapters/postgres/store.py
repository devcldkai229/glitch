"""Catch-up persistence on PostgreSQL (schema `catchup`).

Parameterized SQL only (asyncpg). Settings are compare-and-set on `version`;
daily runs are claimed with FOR UPDATE SKIP LOCKED plus a lease. The only
interpolated SQL text is module constants.
"""
# ruff: noqa: S608

from __future__ import annotations

import json
import uuid
from collections.abc import Sequence
from dataclasses import dataclass
from datetime import date, datetime, time
from typing import Any

import asyncpg


class VersionConflict(Exception):
    """The row changed since the caller read it (If-Match)."""


def _u(v: str) -> uuid.UUID:
    return uuid.UUID(v)


def _j(v: Any) -> Any:
    return json.loads(v) if isinstance(v, str) else v


async def create_pool(dsn: str, *, max_size: int = 8) -> asyncpg.Pool:
    pool = await asyncpg.create_pool(dsn, min_size=1, max_size=max_size, command_timeout=10)
    if pool is None:
        raise RuntimeError("postgres pool not created")
    return pool


@dataclass(frozen=True)
class Segment:
    channel_id: str
    segment_no: int
    community_id: str
    seq_from: int
    seq_to: int
    is_closed: bool
    summary: dict[str, Any]
    meta: dict[str, Any]
    source_hash: bytes
    model_id: str | None
    expires_at: datetime


def _segment(r: asyncpg.Record) -> Segment:
    return Segment(
        channel_id=str(r["channel_id"]),
        segment_no=int(r["segment_no"]),
        community_id=str(r["community_id"]),
        seq_from=int(r["seq_from"]),
        seq_to=int(r["seq_to"]),
        is_closed=bool(r["is_closed"]),
        summary=_j(r["summary"]),
        meta=_j(r["meta"]),
        source_hash=bytes(r["source_hash"]),
        model_id=r["model_id"],
        expires_at=r["expires_at"],
    )


@dataclass(frozen=True)
class DigestRow:
    id: str
    user_id: str
    community_id: str
    kind: str
    payload: dict[str, Any]
    created_at: datetime
    expires_at: datetime


def _digest(r: asyncpg.Record) -> DigestRow:
    return DigestRow(
        id=str(r["id"]),
        user_id=str(r["user_id"]),
        community_id=str(r["community_id"]),
        kind=r["kind"],
        payload=_j(r["payload"]),
        created_at=r["created_at"],
        expires_at=r["expires_at"],
    )


_D_COLS = "id, user_id, community_id, kind, payload, created_at, expires_at"


@dataclass(frozen=True)
class Settings:
    user_id: str
    daily_enabled: bool
    delivery_local_time: time
    timezone: str
    language: str
    last_opened_at: datetime | None
    version: int  # 0 = defaults, no row yet

    def to_json(self) -> dict[str, Any]:
        return {
            "daily_enabled": self.daily_enabled,
            "delivery_local_time": self.delivery_local_time.strftime("%H:%M"),
            "timezone": self.timezone,
            "language": self.language,
            "version": self.version,
        }


def default_settings(user_id: str) -> Settings:
    return Settings(user_id, False, time(7, 30), "Asia/Ho_Chi_Minh", "vi", None, 0)


def _settings(r: asyncpg.Record) -> Settings:
    return Settings(
        user_id=str(r["user_id"]),
        daily_enabled=bool(r["daily_enabled"]),
        delivery_local_time=r["delivery_local_time"],
        timezone=r["timezone"],
        language=r["language"],
        last_opened_at=r["last_opened_at"],
        version=int(r["version"]),
    )


_S_COLS = "user_id, daily_enabled, delivery_local_time, timezone, language, last_opened_at, version"


@dataclass(frozen=True)
class DailyRun:
    user_id: str
    local_date: date
    state: str
    digest_ids: list[str]
    attempts: int


def _run(r: asyncpg.Record) -> DailyRun:
    return DailyRun(
        user_id=str(r["user_id"]),
        local_date=r["local_date"],
        state=r["state"],
        digest_ids=[str(x) for x in r["digest_ids"] or []],
        attempts=int(r["attempts"]),
    )


class Store:
    def __init__(self, pool: asyncpg.Pool) -> None:
        self.pool = pool

    async def ping(self) -> bool:
        try:
            await self.pool.fetchval("SELECT 1")
            return True
        except Exception:
            return False

    # -- segments ------------------------------------------------------------
    async def segments(self, channel_id: str, numbers: Sequence[int], prompt_version: str) -> dict[int, Segment]:
        """Stored, unexpired summaries of these segments."""
        if not numbers:
            return {}
        rows = await self.pool.fetch(
            "SELECT * FROM catchup.segment_summaries WHERE channel_id = $1 AND segment_no = ANY($2::bigint[]) "
            "AND prompt_version = $3 AND expires_at > now()",
            _u(channel_id),
            list(numbers),
            prompt_version,
        )
        return {int(r["segment_no"]): _segment(r) for r in rows}

    async def missing_closed(self, channel_id: str, numbers: Sequence[int], prompt_version: str) -> list[int]:
        """Of these closed segments, the ones with no closed summary yet (warmer)."""
        if not numbers:
            return []
        have = await self.pool.fetch(
            "SELECT segment_no FROM catchup.segment_summaries WHERE channel_id = $1 "
            "AND segment_no = ANY($2::bigint[]) AND prompt_version = $3 AND is_closed AND expires_at > now()",
            _u(channel_id),
            list(numbers),
            prompt_version,
        )
        got = {int(r["segment_no"]) for r in have}
        return [n for n in numbers if n not in got]

    async def put_segment(
        self,
        *,
        channel_id: str,
        segment_no: int,
        prompt_version: str,
        community_id: str,
        seq_from: int,
        seq_to: int,
        is_closed: bool,
        summary: dict[str, Any],
        meta: dict[str, Any],
        source_hash: bytes,
        model_id: str | None,
        ttl_s: int,
    ) -> None:
        """Upsert; a closed summary is never replaced by an open one."""
        await self.pool.execute(
            "INSERT INTO catchup.segment_summaries (channel_id, segment_no, prompt_version, community_id, seq_from, "
            "seq_to, is_closed, summary, meta, source_hash, model_id, expires_at) "
            "VALUES ($1,$2,$3,$4,$5,$6,$7,$8::jsonb,$9::jsonb,$10,$11, now() + make_interval(secs => $12)) "
            "ON CONFLICT (channel_id, segment_no, prompt_version) DO UPDATE SET seq_to = EXCLUDED.seq_to, "
            "is_closed = EXCLUDED.is_closed, summary = EXCLUDED.summary, meta = EXCLUDED.meta, "
            "source_hash = EXCLUDED.source_hash, model_id = EXCLUDED.model_id, created_at = now(), "
            "expires_at = EXCLUDED.expires_at "
            "WHERE NOT catchup.segment_summaries.is_closed OR catchup.segment_summaries.expires_at <= now()",
            _u(channel_id),
            segment_no,
            prompt_version,
            _u(community_id),
            seq_from,
            seq_to,
            is_closed,
            json.dumps(summary, ensure_ascii=False),
            json.dumps(meta),
            source_hash,
            model_id,
            float(ttl_s),
        )

    # -- digests -------------------------------------------------------------
    async def cached_digest(self, user_id: str, community_id: str, kind: str, rhash: bytes) -> DigestRow | None:
        r = await self.pool.fetchrow(
            f"SELECT {_D_COLS} FROM catchup.digests WHERE user_id = $1 AND community_id = $2 AND kind = $3 "
            "AND ranges_hash = $4 AND expires_at > now()",
            _u(user_id),
            _u(community_id),
            kind,
            rhash,
        )
        return _digest(r) if r else None

    async def save_digest(
        self,
        *,
        digest_id: str,
        user_id: str,
        community_id: str,
        kind: str,
        rhash: bytes,
        payload: dict[str, Any],
        model_id: str | None,
        prompt_version: str,
        input_tokens: int | None,
        output_tokens: int | None,
        ttl_s: int,
    ) -> DigestRow:
        """Insert or refresh the digest of this scope; the id stays stable."""
        r = await self.pool.fetchrow(
            "INSERT INTO catchup.digests (id, user_id, community_id, kind, ranges_hash, payload, model_id, "
            "prompt_version, input_tokens, output_tokens, expires_at) "
            "VALUES ($1,$2,$3,$4,$5,$6::jsonb,$7,$8,$9,$10, now() + make_interval(secs => $11)) "
            "ON CONFLICT (user_id, community_id, kind, ranges_hash) DO UPDATE SET payload = EXCLUDED.payload, "
            "model_id = EXCLUDED.model_id, prompt_version = EXCLUDED.prompt_version, "
            "input_tokens = EXCLUDED.input_tokens, output_tokens = EXCLUDED.output_tokens, created_at = now(), "
            f"expires_at = EXCLUDED.expires_at RETURNING {_D_COLS}",
            _u(digest_id),
            _u(user_id),
            _u(community_id),
            kind,
            rhash,
            json.dumps(payload, ensure_ascii=False),
            model_id,
            prompt_version,
            input_tokens,
            output_tokens,
            float(ttl_s),
        )
        if r is None:
            raise RuntimeError("digest upsert returned no row")
        return _digest(r)

    async def get_digest(self, digest_id: str) -> DigestRow | None:
        r = await self.pool.fetchrow(
            f"SELECT {_D_COLS} FROM catchup.digests WHERE id = $1 AND expires_at > now()", _u(digest_id)
        )
        return _digest(r) if r else None

    async def digests_by_ids(self, ids: Sequence[str]) -> list[DigestRow]:
        if not ids:
            return []
        rows = await self.pool.fetch(
            f"SELECT {_D_COLS} FROM catchup.digests WHERE id = ANY($1::uuid[]) AND expires_at > now()",
            [_u(i) for i in ids],
        )
        order = {i: n for n, i in enumerate(ids)}
        return sorted((_digest(r) for r in rows), key=lambda d: order.get(d.id, 0))

    async def record_feedback(self, digest_id: str, user_id: str, rating: int, reason: str | None) -> None:
        await self.pool.execute(
            "INSERT INTO catchup.digest_feedback (digest_id, user_id, rating, reason) VALUES ($1,$2,$3,$4) "
            "ON CONFLICT (digest_id, user_id) DO UPDATE SET rating = EXCLUDED.rating, reason = EXCLUDED.reason, "
            "created_at = now()",
            _u(digest_id),
            _u(user_id),
            rating,
            reason,
        )

    # -- settings and opens --------------------------------------------------
    async def get_settings(self, user_id: str) -> Settings:
        r = await self.pool.fetchrow(f"SELECT {_S_COLS} FROM catchup.user_settings WHERE user_id = $1", _u(user_id))
        return _settings(r) if r else default_settings(user_id)

    async def put_settings(
        self,
        user_id: str,
        *,
        daily_enabled: bool,
        delivery_local_time: time,
        timezone: str,
        language: str,
        expected_version: int | None,
    ) -> Settings:
        """Create (expected None or 0) or compare-and-set update."""
        if not expected_version:
            r = await self.pool.fetchrow(
                "INSERT INTO catchup.user_settings (user_id, daily_enabled, delivery_local_time, timezone, language) "
                f"VALUES ($1,$2,$3,$4,$5) ON CONFLICT (user_id) DO NOTHING RETURNING {_S_COLS}",
                _u(user_id),
                daily_enabled,
                delivery_local_time,
                timezone,
                language,
            )
            if r is None:
                # A row exists: only an "open" stamp may have created it with defaults.
                cur = await self.get_settings(user_id)
                if expected_version is None and cur.version == 1:
                    return await self.put_settings(
                        user_id,
                        daily_enabled=daily_enabled,
                        delivery_local_time=delivery_local_time,
                        timezone=timezone,
                        language=language,
                        expected_version=1,
                    )
                raise VersionConflict
            return _settings(r)
        r = await self.pool.fetchrow(
            "UPDATE catchup.user_settings SET daily_enabled = $2, delivery_local_time = $3, timezone = $4, "
            "language = $5, updated_at = now(), version = version + 1 WHERE user_id = $1 AND version = $6 "
            f"RETURNING {_S_COLS}",
            _u(user_id),
            daily_enabled,
            delivery_local_time,
            timezone,
            language,
            expected_version,
        )
        if r is None:
            raise VersionConflict
        return _settings(r)

    async def touch_open(self, user_id: str, community_ids: Sequence[str]) -> None:
        """Stamp last_opened_at (14-day rule of the daily digest) and remember
        the communities, in one transaction."""
        async with self.pool.acquire() as conn, conn.transaction():
            await conn.execute(
                "INSERT INTO catchup.user_settings (user_id, last_opened_at) VALUES ($1, now()) "
                "ON CONFLICT (user_id) DO UPDATE SET last_opened_at = now()",
                _u(user_id),
            )
            if community_ids:
                await conn.execute(
                    "INSERT INTO catchup.user_communities (user_id, community_id) "
                    "SELECT $1, unnest($2::uuid[]) ON CONFLICT (user_id, community_id) "
                    "DO UPDATE SET last_opened_at = now()",
                    _u(user_id),
                    [_u(c) for c in community_ids],
                )

    async def user_communities(self, user_id: str, *, days: int = 30, limit: int = 20) -> list[str]:
        rows = await self.pool.fetch(
            "SELECT community_id FROM catchup.user_communities WHERE user_id = $1 "
            "AND last_opened_at > now() - make_interval(days => $2) ORDER BY last_opened_at DESC LIMIT $3",
            _u(user_id),
            days,
            limit,
        )
        return [str(r["community_id"]) for r in rows]

    async def recent_communities(self, *, days: int = 7, limit: int = 200) -> list[str]:
        rows = await self.pool.fetch(
            "SELECT community_id, max(last_opened_at) AS at FROM catchup.user_communities "
            "WHERE last_opened_at > now() - make_interval(days => $1) GROUP BY community_id "
            "ORDER BY at DESC LIMIT $2",
            days,
            limit,
        )
        return [str(r["community_id"]) for r in rows]

    async def purge_community(self, community_id: str) -> int:
        """AI turned off: summaries and digests of that community go (§4)."""
        async with self.pool.acquire() as conn, conn.transaction():
            a = await conn.execute("DELETE FROM catchup.segment_summaries WHERE community_id = $1", _u(community_id))
            b = await conn.execute("DELETE FROM catchup.digests WHERE community_id = $1", _u(community_id))
        return int(a.split()[-1]) + int(b.split()[-1])

    # -- daily runs ----------------------------------------------------------
    async def schedule_daily(self, *, window_minutes: int = 15, idle_days: int = 14) -> int:
        """Create today's PENDING run for users whose delivery time is in the
        window (their timezone), who opened the app in the last 14 days."""
        r = await self.pool.execute(
            "INSERT INTO catchup.daily_runs (user_id, local_date, state) "
            "SELECT s.user_id, (now() AT TIME ZONE s.timezone)::date, 'PENDING' FROM catchup.user_settings s "
            "WHERE s.daily_enabled "
            "AND (now() AT TIME ZONE s.timezone)::time >= s.delivery_local_time "
            "AND (now() AT TIME ZONE s.timezone)::time < s.delivery_local_time + make_interval(mins => $1) "
            "AND s.last_opened_at > now() - make_interval(days => $2) "
            "ON CONFLICT (user_id, local_date) DO NOTHING",
            window_minutes,
            idle_days,
        )
        return int(r.split()[-1])

    async def claim_daily(self, *, limit: int = 10, lease_s: int = 300) -> list[DailyRun]:
        rows = await self.pool.fetch(
            "UPDATE catchup.daily_runs d SET attempts = d.attempts + 1, "
            "lease_until = now() + make_interval(secs => $2), updated_at = now() "
            "WHERE (d.user_id, d.local_date) IN (SELECT user_id, local_date FROM catchup.daily_runs "
            "  WHERE state = 'PENDING' AND (lease_until IS NULL OR lease_until < now()) "
            "  ORDER BY created_at LIMIT $1 FOR UPDATE SKIP LOCKED) "
            "RETURNING d.user_id, d.local_date, d.state, d.digest_ids, d.attempts",
            limit,
            float(lease_s),
        )
        return [_run(r) for r in rows]

    async def finish_daily(
        self,
        run: DailyRun,
        state: str,
        digest_ids: Sequence[str] = (),
        event: dict[str, Any] | None = None,
    ) -> None:
        """Close the run and, when DONE, queue catchup.digest_ready in the same transaction."""
        async with self.pool.acquire() as conn, conn.transaction():
            done = await conn.execute(
                "UPDATE catchup.daily_runs SET state = $3, digest_ids = $4::uuid[], lease_until = NULL, "
                "updated_at = now() WHERE user_id = $1 AND local_date = $2 AND state = 'PENDING'",
                _u(run.user_id),
                run.local_date,
                state,
                [_u(i) for i in digest_ids],
            )
            if event is not None and done.endswith(" 1"):
                await conn.execute(
                    "INSERT INTO catchup.outbox (id, event_type, community_id, payload, traceparent) "
                    "VALUES ($1, $2, $3, $4::jsonb, $5)",
                    uuid.UUID(event["id"]),
                    event["event_type"],
                    _u(event["community_id"]),
                    json.dumps(event["payload"]),
                    event.get("traceparent"),
                )

    async def release_daily(self, run: DailyRun) -> None:
        await self.pool.execute(
            "UPDATE catchup.daily_runs SET lease_until = now() + interval '5 minutes', updated_at = now() "
            "WHERE user_id = $1 AND local_date = $2 AND state = 'PENDING'",
            _u(run.user_id),
            run.local_date,
        )

    async def daily_run(self, user_id: str, local_date: date) -> DailyRun | None:
        r = await self.pool.fetchrow(
            "SELECT user_id, local_date, state, digest_ids, attempts FROM catchup.daily_runs "
            "WHERE user_id = $1 AND local_date = $2",
            _u(user_id),
            local_date,
        )
        return _run(r) if r else None

    # -- outbox --------------------------------------------------------------
    async def outbox_batch(self, limit: int = 20) -> list[asyncpg.Record]:
        return list(
            await self.pool.fetch(
                "SELECT id, event_type, community_id, payload, traceparent, created_at FROM catchup.outbox "
                "WHERE published_at IS NULL AND next_attempt_at <= now() ORDER BY next_attempt_at LIMIT $1",
                limit,
            )
        )

    async def outbox_done(self, event_id: uuid.UUID) -> None:
        await self.pool.execute("UPDATE catchup.outbox SET published_at = now() WHERE id = $1", event_id)

    async def outbox_retry(self, event_id: uuid.UUID, backoff_s: float) -> None:
        await self.pool.execute(
            "UPDATE catchup.outbox SET attempts = attempts + 1, "
            "next_attempt_at = now() + make_interval(secs => $2) WHERE id = $1",
            event_id,
            backoff_s,
        )

    async def outbox_pending(self) -> int:
        return int(await self.pool.fetchval("SELECT count(*) FROM catchup.outbox WHERE published_at IS NULL") or 0)

    # -- janitor -------------------------------------------------------------
    async def janitor(self) -> int:
        n = 0
        for sql in (
            "DELETE FROM catchup.segment_summaries WHERE expires_at < now()",
            "DELETE FROM catchup.digests WHERE expires_at < now()",
            "DELETE FROM catchup.daily_runs WHERE local_date < (now() - interval '30 days')::date",
            "DELETE FROM catchup.outbox WHERE published_at < now() - interval '7 days'",
            "DELETE FROM catchup.user_communities WHERE last_opened_at < now() - interval '90 days'",
        ):
            n += int((await self.pool.execute(sql)).split()[-1])
        return n
