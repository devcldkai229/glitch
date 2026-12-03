"""PostgreSQL adapter (schema `search`), asyncpg with parameterized SQL.

Never holds a transaction across Elasticsearch, Messaging or model calls.
"""

from __future__ import annotations

import uuid
from collections.abc import Iterable, Sequence
from dataclasses import dataclass
from datetime import datetime
from typing import Any

import asyncpg

from search.domain.chunking import Chunk, ExistingChunk


@dataclass(frozen=True)
class LedgerRow:
    message_id: str
    content_revision: int
    status: str


@dataclass(frozen=True)
class LedgerWrite:
    message_id: str
    community_id: str
    channel_id: str
    author_id: str | None
    seq: int
    content_revision: int
    status: str  # ACTIVE | TOMBSTONED
    event_id: str


@dataclass(frozen=True)
class DirtyMark:
    channel_id: str
    community_id: str
    min_seq: int
    lexical: bool = False


@dataclass(frozen=True)
class DirtyClaim:
    channel_id: str
    community_id: str
    min_seq: int
    lexical: bool
    attempts: int
    version: int


@dataclass(frozen=True)
class AuditRecord:
    id: str
    user_id: str
    community_id: str
    question_text: str
    question_hash: bytes
    state: str
    reason: str | None
    answer_text: str | None
    provider: str | None
    model_id: str | None
    prompt_version: str | None
    input_tokens: int
    output_tokens: int
    first_token_ms: int | None
    total_ms: int
    cached: bool
    citations: Sequence[tuple[str, str]]  # (message_id, channel_id)


async def create_pool(dsn: str, *, min_size: int = 2, max_size: int = 10) -> asyncpg.Pool:
    pool = await asyncpg.create_pool(
        dsn, min_size=min_size, max_size=max_size, command_timeout=10, server_settings={"search_path": "search"}
    )
    if pool is None:
        raise RuntimeError("could not create database pool")
    return pool


def _u(v: str | None) -> uuid.UUID | None:
    return uuid.UUID(v) if v else None


class SearchStore:
    def __init__(self, pool: asyncpg.Pool) -> None:
        self.pool = pool

    async def ping(self) -> bool:
        try:
            async with self.pool.acquire() as c:
                return bool(await c.fetchval("SELECT true"))
        except Exception:
            return False

    # ---- event dedupe ----------------------------------------------------
    async def seen_events(self, event_ids: Iterable[str]) -> set[str]:
        ids = [uuid.UUID(e) for e in event_ids]
        if not ids:
            return set()
        rows = await self.pool.fetch(
            "SELECT event_id FROM search.processed_events WHERE event_id = ANY($1::uuid[])", ids
        )
        return {str(r["event_id"]) for r in rows}

    # ---- ledger ----------------------------------------------------------
    async def ledger(self, message_ids: Iterable[str]) -> dict[str, LedgerRow]:
        ids = [uuid.UUID(m) for m in message_ids]
        if not ids:
            return {}
        rows = await self.pool.fetch(
            "SELECT message_id, content_revision, status FROM search.search_projection_ledger "
            "WHERE message_id = ANY($1::uuid[])",
            ids,
        )
        return {
            str(r["message_id"]): LedgerRow(str(r["message_id"]), int(r["content_revision"]), r["status"]) for r in rows
        }

    async def apply(self, writes: Sequence[LedgerWrite], marks: Sequence[DirtyMark], event_ids: Sequence[str]) -> None:
        """Ledger + dirty marks + processed events in one transaction.

        Guard: ACTIVE rows move only forward (same revision re-applies, so a
        retried event whose ES write failed is idempotent); TOMBSTONED is terminal.
        """
        async with self.pool.acquire() as c, c.transaction():
            if writes:
                await c.executemany(
                    """
                    INSERT INTO search.search_projection_ledger AS l
                        (message_id, community_id, channel_id, author_id, seq, content_revision, status,
                         last_event_id, indexed_at)
                    VALUES ($1, $2, $3, $4, $5, $6, $7, $8, now())
                    ON CONFLICT (message_id) DO UPDATE
                       SET content_revision = GREATEST(l.content_revision, EXCLUDED.content_revision),
                           status = CASE WHEN l.status = 'TOMBSTONED' THEN l.status ELSE EXCLUDED.status END,
                           author_id = COALESCE(l.author_id, EXCLUDED.author_id),
                           last_event_id = EXCLUDED.last_event_id, indexed_at = now()
                     WHERE l.status = 'ACTIVE'
                       AND (EXCLUDED.status = 'TOMBSTONED' OR l.content_revision <= EXCLUDED.content_revision)
                    """,
                    [
                        (
                            uuid.UUID(w.message_id),
                            uuid.UUID(w.community_id),
                            uuid.UUID(w.channel_id),
                            _u(w.author_id),
                            w.seq,
                            w.content_revision,
                            w.status,
                            uuid.UUID(w.event_id),
                        )
                        for w in writes
                    ],
                )
            await self._mark(c, marks)
            if event_ids:
                await c.executemany(
                    "INSERT INTO search.processed_events (event_id) VALUES ($1) ON CONFLICT DO NOTHING",
                    [(uuid.UUID(e),) for e in event_ids],
                )

    async def tombstone_channel(self, channel_id: str) -> None:
        await self.pool.execute(
            "UPDATE search.search_projection_ledger SET status = 'TOMBSTONED', indexed_at = now() "
            "WHERE channel_id = $1 AND status = 'ACTIVE'",
            uuid.UUID(channel_id),
        )

    async def tombstone_author(self, channel_id: str, author_id: str) -> int | None:
        """Returns the lowest affected seq (for chunk rebuild) or None."""
        v = await self.pool.fetchval(
            """
            WITH t AS (
                UPDATE search.search_projection_ledger SET status = 'TOMBSTONED', indexed_at = now()
                 WHERE channel_id = $1 AND author_id = $2 AND status = 'ACTIVE'
                RETURNING seq)
            SELECT min(seq) FROM t
            """,
            uuid.UUID(channel_id),
            uuid.UUID(author_id),
        )
        return int(v) if v is not None else None

    # ---- dirty channels --------------------------------------------------
    @staticmethod
    async def _mark(c: asyncpg.Connection | asyncpg.pool.PoolConnectionProxy, marks: Sequence[DirtyMark]) -> None:
        if not marks:
            return
        merged: dict[str, DirtyMark] = {}
        for m in marks:
            prev = merged.get(m.channel_id)
            merged[m.channel_id] = (
                m
                if prev is None
                else DirtyMark(m.channel_id, m.community_id, min(prev.min_seq, m.min_seq), prev.lexical or m.lexical)
            )
        await c.executemany(
            """
            INSERT INTO search.chunk_dirty_channels AS d (channel_id, community_id, min_seq, lexical)
            VALUES ($1, $2, $3, $4)
            ON CONFLICT (channel_id) DO UPDATE
               SET min_seq = LEAST(d.min_seq, EXCLUDED.min_seq),
                   lexical = d.lexical OR EXCLUDED.lexical,
                   version = d.version + 1
            """,
            [
                (uuid.UUID(m.channel_id), uuid.UUID(m.community_id), max(0, m.min_seq), m.lexical)
                for m in merged.values()
            ],
        )

    async def mark_dirty(self, marks: Sequence[DirtyMark]) -> None:
        async with self.pool.acquire() as c, c.transaction():
            await self._mark(c, marks)

    async def claim_dirty(self, *, limit: int, debounce_s: int, lease_s: int = 600) -> list[DirtyClaim]:
        rows = await self.pool.fetch(
            """
            WITH due AS (
                SELECT channel_id FROM search.chunk_dirty_channels
                 WHERE dirty_since < now() - make_interval(secs => $2)
                   AND (claimed_until IS NULL OR claimed_until < now())
                 ORDER BY dirty_since
                 LIMIT $1
                 FOR UPDATE SKIP LOCKED)
            UPDATE search.chunk_dirty_channels d
               SET claimed_until = now() + make_interval(secs => $3), attempts = d.attempts + 1
              FROM due WHERE d.channel_id = due.channel_id
            RETURNING d.channel_id, d.community_id, d.min_seq, d.lexical, d.attempts, d.version
            """,
            limit,
            float(debounce_s),
            float(lease_s),
        )
        return [
            DirtyClaim(
                str(r["channel_id"]),
                str(r["community_id"]),
                int(r["min_seq"]),
                bool(r["lexical"]),
                int(r["attempts"]),
                int(r["version"]),
            )
            for r in rows
        ]

    async def dirty_backlog(self) -> tuple[int, float]:
        """Queue size and the age in seconds of its oldest entry (0 when empty)."""
        row = await self.pool.fetchrow(
            "SELECT count(*) AS n, COALESCE(EXTRACT(EPOCH FROM now() - min(dirty_since)), 0) AS age"
            " FROM search.chunk_dirty_channels"
        )
        return (int(row["n"]), float(row["age"])) if row else (0, 0.0)

    async def finish_dirty(self, claim: DirtyClaim) -> None:
        async with self.pool.acquire() as c, c.transaction():
            done = await c.execute(
                "DELETE FROM search.chunk_dirty_channels WHERE channel_id = $1 AND version = $2",
                uuid.UUID(claim.channel_id),
                claim.version,
            )
            if done.endswith(" 0"):
                # Re-marked while we worked: release the lease, keep the merged min_seq.
                await c.execute(
                    "UPDATE search.chunk_dirty_channels SET claimed_until = NULL, attempts = 0 WHERE channel_id = $1",
                    uuid.UUID(claim.channel_id),
                )

    async def continue_dirty(self, claim: DirtyClaim, next_min_seq: int, debounce_s: int) -> None:
        """Partial progress: keep the row, move min_seq forward, make it due now."""
        await self.pool.execute(
            """
            UPDATE search.chunk_dirty_channels
               SET min_seq = CASE WHEN version = $2 THEN $3 ELSE LEAST(min_seq, $3) END,
                   claimed_until = NULL, attempts = 0,
                   dirty_since = now() - make_interval(secs => $4)
             WHERE channel_id = $1
            """,
            uuid.UUID(claim.channel_id),
            claim.version,
            next_min_seq,
            float(debounce_s + 1),
        )

    async def release_dirty(self, claim: DirtyClaim, *, backoff_s: int) -> None:
        await self.pool.execute(
            "UPDATE search.chunk_dirty_channels SET claimed_until = now() + make_interval(secs => $2) "
            "WHERE channel_id = $1",
            uuid.UUID(claim.channel_id),
            float(backoff_s),
        )

    async def drop_dirty(self, claim: DirtyClaim) -> None:
        await self.pool.execute(
            "DELETE FROM search.chunk_dirty_channels WHERE channel_id = $1 AND version = $2",
            uuid.UUID(claim.channel_id),
            claim.version,
        )

    # ---- chunk ledger ----------------------------------------------------
    async def chunks_from(self, index_name: str, channel_id: str, min_seq: int) -> list[ExistingChunk]:
        """Chunks touching seq >= min_seq, plus the channel's last chunk (an open window may grow)."""
        rows = await self.pool.fetch(
            """
            (SELECT id, seq_from, seq_to, content_hash FROM search.knowledge_chunks
              WHERE channel_id = $1 AND index_name = $2 AND seq_to >= $3)
            UNION
            (SELECT id, seq_from, seq_to, content_hash FROM search.knowledge_chunks
              WHERE channel_id = $1 AND index_name = $2
              ORDER BY seq_to DESC LIMIT 1)
            """,
            uuid.UUID(channel_id),
            index_name,
            min_seq,
        )
        return [
            ExistingChunk(str(r["id"]), int(r["seq_from"]), int(r["seq_to"]), bytes(r["content_hash"])) for r in rows
        ]

    async def save_chunks(
        self, index_name: str, community_id: str, upsert: Sequence[Chunk], delete_ids: Sequence[str]
    ) -> None:
        async with self.pool.acquire() as c, c.transaction():
            if delete_ids:
                await c.execute(
                    "DELETE FROM search.knowledge_chunks WHERE id = ANY($1::uuid[])", [uuid.UUID(i) for i in delete_ids]
                )
            if upsert:
                await c.executemany(
                    """
                    INSERT INTO search.knowledge_chunks
                        (id, community_id, channel_id, thread_root_id, seq_from, seq_to, message_ids,
                         content_hash, index_name)
                    VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
                    ON CONFLICT (id) DO UPDATE
                       SET seq_to = EXCLUDED.seq_to, message_ids = EXCLUDED.message_ids,
                           content_hash = EXCLUDED.content_hash
                    """,
                    [
                        (
                            uuid.UUID(ch.chunk_id),
                            uuid.UUID(community_id),
                            uuid.UUID(ch.channel_id),
                            _u(ch.thread_root_id),
                            ch.seq_from,
                            ch.seq_to,
                            [uuid.UUID(m) for m in ch.message_ids],
                            ch.content_hash,
                            index_name,
                        )
                        for ch in upsert
                    ],
                )

    async def delete_community_chunks(self, community_id: str) -> None:
        await self.pool.execute("DELETE FROM search.knowledge_chunks WHERE community_id = $1", uuid.UUID(community_id))

    async def delete_channel(self, channel_id: str) -> None:
        async with self.pool.acquire() as c, c.transaction():
            await c.execute("DELETE FROM search.knowledge_chunks WHERE channel_id = $1", uuid.UUID(channel_id))
            await c.execute("DELETE FROM search.chunk_dirty_channels WHERE channel_id = $1", uuid.UUID(channel_id))

    async def delete_community(self, community_id: str) -> None:
        cid = uuid.UUID(community_id)
        async with self.pool.acquire() as c, c.transaction():
            await c.execute("DELETE FROM search.knowledge_chunks WHERE community_id = $1", cid)
            await c.execute("DELETE FROM search.chunk_dirty_channels WHERE community_id = $1", cid)
            await c.execute(
                "UPDATE search.search_projection_ledger SET status = 'TOMBSTONED' WHERE community_id = $1", cid
            )

    async def chunk_channels(self, community_id: str) -> list[str]:
        rows = await self.pool.fetch(
            "SELECT DISTINCT channel_id FROM search.knowledge_chunks WHERE community_id = $1", uuid.UUID(community_id)
        )
        return [str(r["channel_id"]) for r in rows]

    # ---- index definitions -----------------------------------------------
    async def active_index(self, alias: str) -> tuple[str, str | None, int | None] | None:
        r = await self.pool.fetchrow(
            "SELECT index_name, embed_model, dimensions FROM search.search_index_definitions "
            "WHERE alias = $1 AND state = 'ACTIVE'",
            alias,
        )
        return (r["index_name"], r["embed_model"], r["dimensions"]) if r else None

    async def register_index(
        self, index_name: str, alias: str, embed_model: str | None, dimensions: int | None
    ) -> None:
        await self.pool.execute(
            """
            INSERT INTO search.search_index_definitions (index_name, alias, embed_model, dimensions, state)
            SELECT $1, $2, $3, $4, 'ACTIVE'
             WHERE NOT EXISTS (SELECT 1 FROM search.search_index_definitions WHERE alias = $2 AND state = 'ACTIVE')
            ON CONFLICT (index_name) DO NOTHING
            """,
            index_name,
            alias,
            embed_model,
            dimensions,
        )

    # ---- RAG audit -------------------------------------------------------
    async def record_ask(self, a: AuditRecord) -> None:
        async with self.pool.acquire() as c, c.transaction():
            await c.execute(
                """
                INSERT INTO search.rag_query_audit
                    (id, user_id, community_id, question_text, question_hash, state, reason, answer_text,
                     provider, model_id, prompt_version, input_tokens, output_tokens, first_token_ms, total_ms,
                     cached)
                VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16)
                ON CONFLICT (id) DO NOTHING
                """,
                uuid.UUID(a.id),
                uuid.UUID(a.user_id),
                uuid.UUID(a.community_id),
                a.question_text,
                a.question_hash,
                a.state,
                a.reason,
                a.answer_text,
                a.provider,
                a.model_id,
                a.prompt_version,
                a.input_tokens,
                a.output_tokens,
                a.first_token_ms,
                a.total_ms,
                a.cached,
            )
            if a.citations:
                await c.executemany(
                    "INSERT INTO search.rag_answer_citations (query_id, ordinal, message_id, channel_id) "
                    "VALUES ($1, $2, $3, $4) ON CONFLICT DO NOTHING",
                    [(uuid.UUID(a.id), i + 1, uuid.UUID(m), uuid.UUID(ch)) for i, (m, ch) in enumerate(a.citations)],
                )

    async def record_feedback(self, query_id: str, user_id: str, rating: int, issue_type: str | None) -> bool:
        """Only the asker can rate their own answer; False = not found (404)."""
        r = await self.pool.fetchval(
            """
            INSERT INTO search.rag_feedback (query_id, user_id, rating, issue_type)
            SELECT q.id, $2, $3, $4 FROM search.rag_query_audit q WHERE q.id = $1 AND q.user_id = $2
            ON CONFLICT (query_id, user_id) DO UPDATE
               SET rating = EXCLUDED.rating, issue_type = EXCLUDED.issue_type, created_at = now()
            RETURNING 1
            """,
            uuid.UUID(query_id),
            uuid.UUID(user_id),
            rating,
            issue_type,
        )
        return r is not None

    async def ask_owner(self, query_id: str) -> str | None:
        v = await self.pool.fetchval("SELECT user_id FROM search.rag_query_audit WHERE id = $1", uuid.UUID(query_id))
        return str(v) if v else None

    async def erase_user(self, user_id: str) -> None:
        uid = uuid.UUID(user_id)
        async with self.pool.acquire() as c, c.transaction():
            await c.execute("DELETE FROM search.rag_feedback WHERE user_id = $1", uid)
            await c.execute("DELETE FROM search.rag_query_audit WHERE user_id = $1", uid)

    async def retention_sweep(self, *, text_days: int = 30, event_days: int = 7, batch: int = 5000) -> dict[str, int]:
        nulled = await self.pool.execute(
            """
            UPDATE search.rag_query_audit SET question_text = NULL, answer_text = NULL
             WHERE id IN (SELECT id FROM search.rag_query_audit
                           WHERE created_at < now() - make_interval(days => $1)
                             AND (question_text IS NOT NULL OR answer_text IS NOT NULL)
                           LIMIT $2)
            """,
            text_days,
            batch,
        )
        swept = await self.pool.execute(
            """
            DELETE FROM search.processed_events
             WHERE event_id IN (SELECT event_id FROM search.processed_events
                                 WHERE processed_at < now() - make_interval(days => $1) LIMIT $2)
            """,
            event_days,
            batch,
        )
        return {"audit_text_nulled": int(nulled.split()[-1]), "events_swept": int(swept.split()[-1])}


def iso(dt: datetime) -> str:
    return dt.isoformat().replace("+00:00", "Z")


def row_dict(r: asyncpg.Record) -> dict[str, Any]:
    return dict(r.items())
