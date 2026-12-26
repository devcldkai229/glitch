"""Progress of the full backfill (search.backfill_channels)."""

from __future__ import annotations

import uuid
from collections.abc import Sequence
from dataclasses import dataclass

import asyncpg

from search.adapters.postgres.store import LedgerWrite


@dataclass(frozen=True)
class BackfillClaim:
    channel_id: str
    community_id: str
    next_seq: int


@dataclass(frozen=True)
class BackfillStatus:
    channels: int = 0
    lexical_done: int = 0
    messages: int = 0
    semantic_todo: int = 0
    semantic_queued: int = 0


class BackfillStore:
    def __init__(self, pool: asyncpg.Pool) -> None:
        self.pool = pool

    async def last_planned(self) -> str:
        v = await self.pool.fetchval(
            "SELECT community_id FROM search.backfill_channels ORDER BY community_id DESC LIMIT 1"
        )
        return str(v) if v else ""

    async def plan(self, rows: Sequence[tuple[str, str, bool]]) -> None:
        """(channel, community, ai). Known channels keep their progress."""
        if not rows:
            return
        await self.pool.execute(
            """
            INSERT INTO search.backfill_channels AS b (channel_id, community_id, ai)
            SELECT * FROM unnest($1::uuid[], $2::uuid[], $3::boolean[])
            ON CONFLICT (channel_id) DO UPDATE SET ai = EXCLUDED.ai WHERE b.ai IS DISTINCT FROM EXCLUDED.ai
            """,
            [uuid.UUID(r[0]) for r in rows],
            [uuid.UUID(r[1]) for r in rows],
            [r[2] for r in rows],
        )

    async def claim(self, limit: int, lease_s: int = 300) -> list[BackfillClaim]:
        rows = await self.pool.fetch(
            """
            WITH todo AS (
                SELECT channel_id FROM search.backfill_channels
                 WHERE lexical_done IS NULL AND (claimed_until IS NULL OR claimed_until < now())
                 ORDER BY channel_id LIMIT $1 FOR UPDATE SKIP LOCKED)
            UPDATE search.backfill_channels b SET claimed_until = now() + make_interval(secs => $2)
              FROM todo WHERE b.channel_id = todo.channel_id
            RETURNING b.channel_id, b.community_id, b.next_seq
            """,
            limit,
            float(lease_s),
        )
        return [BackfillClaim(str(r["channel_id"]), str(r["community_id"]), int(r["next_seq"])) for r in rows]

    async def tombstoned(self, message_ids: Sequence[str]) -> set[str]:
        if not message_ids:
            return set()
        rows = await self.pool.fetch(
            "SELECT message_id FROM search.search_projection_ledger "
            "WHERE message_id = ANY($1::uuid[]) AND status = 'TOMBSTONED'",
            [uuid.UUID(m) for m in message_ids],
        )
        return {str(r["message_id"]) for r in rows}

    async def advance(
        self, channel_id: str, next_seq: int, writes: Sequence[LedgerWrite], *, done: bool, lease_s: int = 300
    ) -> None:
        """Ledger rows and the cursor move together. A ledger row that exists came
        from a live event, so it is at least as new and stays as it is."""
        async with self.pool.acquire() as c, c.transaction():
            if writes:
                await c.execute(
                    """
                    INSERT INTO search.search_projection_ledger
                        (message_id, community_id, channel_id, author_id, seq, content_revision, status, last_event_id)
                    SELECT m, $2, $3, a, s, r, 'ACTIVE', $7
                      FROM unnest($1::uuid[], $4::uuid[], $5::bigint[], $6::int[]) AS t(m, a, s, r)
                    ON CONFLICT (message_id) DO NOTHING
                    """,
                    [uuid.UUID(w.message_id) for w in writes],
                    uuid.UUID(writes[0].community_id),
                    uuid.UUID(channel_id),
                    [uuid.UUID(w.author_id) if w.author_id else None for w in writes],
                    [w.seq for w in writes],
                    [w.content_revision for w in writes],
                    uuid.UUID(writes[0].event_id),
                )
            await c.execute(
                """
                UPDATE search.backfill_channels
                   SET next_seq = GREATEST(next_seq, $2), indexed = indexed + $3,
                       lexical_done = CASE WHEN $4 THEN now() END,
                       claimed_until = CASE WHEN $4 THEN NULL ELSE now() + make_interval(secs => $5) END
                 WHERE channel_id = $1
                """,
                uuid.UUID(channel_id),
                next_seq,
                len(writes),
                done,
                float(lease_s),
            )

    async def release(self, channel_ids: Sequence[str]) -> None:
        if channel_ids:
            await self.pool.execute(
                "UPDATE search.backfill_channels SET claimed_until = NULL WHERE channel_id = ANY($1::uuid[])",
                [uuid.UUID(c) for c in channel_ids],
            )

    async def feed_semantic(self, queue_target: int, debounce_s: int = 0) -> int:
        """Top the chunker's queue up to `queue_target` with old AI channels, never
        above it, so new messages do not wait behind the whole history. History has
        nothing to wait for, so it enters with the chunker's debounce already served."""
        done = await self.pool.execute(
            """
            WITH room AS (SELECT GREATEST(0, $1::int - count(*)) AS n FROM search.chunk_dirty_channels),
            todo AS (
                SELECT channel_id, community_id FROM search.backfill_channels
                 WHERE ai AND lexical_done IS NOT NULL AND semantic_queued IS NULL
                 ORDER BY channel_id LIMIT (SELECT n FROM room) FOR UPDATE SKIP LOCKED),
            upd AS (
                UPDATE search.backfill_channels b SET semantic_queued = now()
                  FROM todo WHERE b.channel_id = todo.channel_id)
            INSERT INTO search.chunk_dirty_channels AS d (channel_id, community_id, min_seq, dirty_since)
            SELECT channel_id, community_id, 0, now() - make_interval(secs => $2) FROM todo
            ON CONFLICT (channel_id) DO UPDATE SET min_seq = 0, version = d.version + 1
            """,
            queue_target,
            float(debounce_s),
        )
        return int(done.split()[-1])

    async def status(self) -> BackfillStatus:
        r = await self.pool.fetchrow(
            """
            SELECT count(*) AS channels, count(lexical_done) AS done, COALESCE(sum(indexed), 0)::bigint AS messages,
                   count(*) FILTER (WHERE ai AND semantic_queued IS NULL) AS todo, count(semantic_queued) AS queued
              FROM search.backfill_channels
            """
        )
        if r is None:  # an aggregate always returns a row
            return BackfillStatus()
        return BackfillStatus(int(r["channels"]), int(r["done"]), int(r["messages"]), int(r["todo"]), int(r["queued"]))
