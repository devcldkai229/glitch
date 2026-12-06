"""Q&A persistence on PostgreSQL (schema `qa`).

Parameterized SQL only (asyncpg). Mutable rows are compare-and-set on
`version`; worker claims use FOR UPDATE SKIP LOCKED plus a lease so a crashed
worker's rows come back. One business operation = one transaction on one
connection. The only interpolated SQL text is module constants.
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


class VersionConflict(Exception):
    """The row changed since the caller read it (If-Match / expected version)."""


def _u(v: str) -> uuid.UUID:
    return uuid.UUID(v)


def _s(v: Any) -> str | None:
    return None if v is None else str(v)


async def create_pool(dsn: str, *, max_size: int = 8) -> asyncpg.Pool:
    pool = await asyncpg.create_pool(dsn, min_size=1, max_size=max_size, command_timeout=10)
    if pool is None:
        raise RuntimeError("postgres pool not created")
    return pool


# ---- rows ------------------------------------------------------------------


@dataclass(frozen=True)
class ChannelConfig:
    channel_id: str
    community_id: str
    mode: str
    min_confidence: float
    public_delay_s: int
    updated_by: str
    updated_at: datetime | None
    version: int

    def to_json(self) -> dict[str, Any]:
        return {
            "channel_id": self.channel_id,
            "community_id": self.community_id,
            "mode": self.mode,
            "min_confidence": self.min_confidence,
            "public_delay_s": self.public_delay_s,
            "updated_at": self.updated_at.isoformat() if self.updated_at else None,
            "version": self.version,
        }


def _config(r: asyncpg.Record) -> ChannelConfig:
    return ChannelConfig(
        channel_id=str(r["channel_id"]),
        community_id=str(r["community_id"]),
        mode=r["mode"],
        min_confidence=float(r["min_confidence"]),
        public_delay_s=int(r["public_delay_s"]),
        updated_by=str(r["updated_by"]),
        updated_at=r["updated_at"],
        version=int(r["version"]),
    )


@dataclass(frozen=True)
class Question:
    message_id: str
    community_id: str
    channel_id: str
    asker_id: str
    seq: int
    mode: str
    detect_score: float
    state: str
    attempts: int
    due_at: datetime
    created_at: datetime


_Q_COLS = "message_id, community_id, channel_id, asker_id, seq, mode, detect_score, state, attempts, due_at, created_at"


def _question(r: asyncpg.Record) -> Question:
    return Question(
        message_id=str(r["message_id"]),
        community_id=str(r["community_id"]),
        channel_id=str(r["channel_id"]),
        asker_id=str(r["asker_id"]),
        seq=int(r["seq"]),
        mode=r["mode"],
        detect_score=float(r["detect_score"]),
        state=r["state"],
        attempts=int(r["attempts"]),
        due_at=r["due_at"],
        created_at=r["created_at"],
    )


@dataclass(frozen=True)
class Suggestion:
    id: str
    message_id: str
    community_id: str
    channel_id: str
    asker_id: str
    mode: str
    answer_md: str
    confidence: float
    evidence: list[dict[str, Any]]
    card_ids: list[str]
    bot_message_id: str | None
    state: str
    created_at: datetime
    version: int

    def to_json(self) -> dict[str, Any]:
        return {
            "id": self.id,
            "message_id": self.message_id,
            "channel_id": self.channel_id,
            "mode": self.mode,
            "answer_md": self.answer_md,
            "confidence": self.confidence,
            "sources": [
                {"ref": e.get("ref"), "message_id": e.get("message_id"), "channel_id": e.get("channel_id")}
                for e in self.evidence
            ],
            "card_ids": self.card_ids,
            "bot_message_id": self.bot_message_id,
            "state": self.state,
            "created_at": self.created_at.isoformat(),
        }


_S_COLS = (
    "id, message_id, community_id, channel_id, asker_id, mode, answer_md, confidence, evidence, card_ids, "
    "bot_message_id, state, created_at, version"
)


def _suggestion(r: asyncpg.Record) -> Suggestion:
    ev = r["evidence"]
    return Suggestion(
        id=str(r["id"]),
        message_id=str(r["message_id"]),
        community_id=str(r["community_id"]),
        channel_id=str(r["channel_id"]),
        asker_id=str(r["asker_id"]),
        mode=r["mode"],
        answer_md=r["answer_md"],
        confidence=float(r["confidence"]),
        evidence=json.loads(ev) if isinstance(ev, str) else list(ev or []),
        card_ids=[str(c) for c in r["card_ids"] or []],
        bot_message_id=_s(r["bot_message_id"]),
        state=r["state"],
        created_at=r["created_at"],
        version=int(r["version"]),
    )


@dataclass(frozen=True)
class NewSuggestion:
    id: str
    message_id: str
    community_id: str
    channel_id: str
    asker_id: str
    mode: str
    answer_md: str
    confidence: float
    evidence: list[dict[str, Any]]
    card_ids: list[str]
    provider: str
    model_id: str
    prompt_version: str
    input_tokens: int
    output_tokens: int


@dataclass(frozen=True)
class Card:
    id: str
    community_id: str
    channel_id: str
    title: str
    question_canonical: str
    answer_md: str
    tags: list[str]
    source_message_ids: list[str]
    status: str
    confidence: float | None
    origin: str
    revision: int
    created_at: datetime
    updated_at: datetime
    version: int

    def to_json(self) -> dict[str, Any]:
        return {
            "id": self.id,
            "community_id": self.community_id,
            "channel_id": self.channel_id,
            "title": self.title,
            "question": self.question_canonical,
            "answer_md": self.answer_md,
            "tags": self.tags,
            "source_message_ids": self.source_message_ids,
            "status": self.status,
            "confidence": self.confidence,
            "origin": self.origin,
            "revision": self.revision,
            "created_at": self.created_at.isoformat(),
            "updated_at": self.updated_at.isoformat(),
            "version": self.version,
        }


_C_COLS = (
    "id, community_id, channel_id, title, question_canonical, answer_md, tags, source_message_ids, status, "
    "confidence, origin, revision, created_at, updated_at, version"
)


def _card(r: asyncpg.Record) -> Card:
    return Card(
        id=str(r["id"]),
        community_id=str(r["community_id"]),
        channel_id=str(r["channel_id"]),
        title=r["title"],
        question_canonical=r["question_canonical"],
        answer_md=r["answer_md"],
        tags=list(r["tags"] or []),
        source_message_ids=[str(x) for x in r["source_message_ids"] or []],
        status=r["status"],
        confidence=None if r["confidence"] is None else float(r["confidence"]),
        origin=r["origin"],
        revision=int(r["revision"]),
        created_at=r["created_at"],
        updated_at=r["updated_at"],
        version=int(r["version"]),
    )


@dataclass(frozen=True)
class CurationJob:
    message_id: str
    community_id: str
    channel_id: str
    answer_ids: list[str]
    attempts: int


@dataclass(frozen=True)
class Stats:
    questions: int
    suggested: int
    answered_by_human: int
    resolved: int
    skipped: int
    public_replies: int
    helpful: int
    not_helpful: int
    cards_published: int
    cards_review: int

    def to_json(self) -> dict[str, int]:
        return dict(self.__dict__)


# ---- store -----------------------------------------------------------------


class Store:
    def __init__(self, pool: asyncpg.Pool) -> None:
        self.pool = pool

    async def ping(self) -> bool:
        try:
            await self.pool.fetchval("SELECT 1")
            return True
        except Exception:
            return False

    # -- channel configs ---------------------------------------------------
    async def get_config(self, channel_id: str) -> ChannelConfig | None:
        r = await self.pool.fetchrow(
            "SELECT channel_id, community_id, mode, min_confidence, public_delay_s, updated_by, updated_at, version "
            "FROM qa.channel_configs WHERE channel_id = $1",
            _u(channel_id),
        )
        return _config(r) if r else None

    async def active_configs(self, limit: int = 2000) -> list[ChannelConfig]:
        rows = await self.pool.fetch(
            "SELECT channel_id, community_id, mode, min_confidence, public_delay_s, updated_by, updated_at, version "
            "FROM qa.channel_configs WHERE mode <> 'OFF' ORDER BY channel_id LIMIT $1",
            limit,
        )
        return [_config(r) for r in rows]

    async def put_config(
        self,
        *,
        channel_id: str,
        community_id: str,
        mode: str,
        min_confidence: float,
        public_delay_s: int,
        updated_by: str,
        expected_version: int | None,
        start_seq: int,
    ) -> ChannelConfig:
        """Create (expected_version None) or compare-and-set update. Turning a
        channel on starts its cursor at `start_seq`, so history is never scanned."""
        async with self.pool.acquire() as conn, conn.transaction():
            if expected_version is None:
                r = await conn.fetchrow(
                    "INSERT INTO qa.channel_configs "
                    "(channel_id, community_id, mode, min_confidence, public_delay_s, updated_by) "
                    "VALUES ($1, $2, $3, $4, $5, $6) ON CONFLICT (channel_id) DO NOTHING "
                    "RETURNING channel_id, community_id, mode, min_confidence, public_delay_s, updated_by, "
                    "updated_at, version",
                    _u(channel_id),
                    _u(community_id),
                    mode,
                    min_confidence,
                    public_delay_s,
                    _u(updated_by),
                )
            else:
                r = await conn.fetchrow(
                    "UPDATE qa.channel_configs SET mode = $2, min_confidence = $3, public_delay_s = $4, "
                    "updated_by = $5, updated_at = now(), version = version + 1 "
                    "WHERE channel_id = $1 AND version = $6 "
                    "RETURNING channel_id, community_id, mode, min_confidence, public_delay_s, updated_by, "
                    "updated_at, version",
                    _u(channel_id),
                    mode,
                    min_confidence,
                    public_delay_s,
                    _u(updated_by),
                    expected_version,
                )
            if r is None:
                raise VersionConflict
            if mode != "OFF":
                # Re-enabling skips what was posted while the channel was off.
                await conn.execute(
                    "INSERT INTO qa.channel_cursors (channel_id, last_seen_seq) VALUES ($1, $2) "
                    "ON CONFLICT (channel_id) DO UPDATE SET last_seen_seq = GREATEST(qa.channel_cursors.last_seen_seq, "
                    "EXCLUDED.last_seen_seq), updated_at = now()",
                    _u(channel_id),
                    start_seq,
                )
            return _config(r)

    # -- cursors -------------------------------------------------------------
    async def cursors(self, channel_ids: Sequence[str]) -> dict[str, int]:
        if not channel_ids:
            return {}
        rows = await self.pool.fetch(
            "SELECT channel_id, last_seen_seq FROM qa.channel_cursors WHERE channel_id = ANY($1::uuid[])",
            [_u(c) for c in channel_ids],
        )
        return {str(r["channel_id"]): int(r["last_seen_seq"]) for r in rows}

    async def advance_cursor(self, channel_id: str, seq: int) -> None:
        await self.pool.execute(
            "INSERT INTO qa.channel_cursors (channel_id, last_seen_seq) VALUES ($1, $2) "
            "ON CONFLICT (channel_id) DO UPDATE SET last_seen_seq = GREATEST(qa.channel_cursors.last_seen_seq, "
            "EXCLUDED.last_seen_seq), updated_at = now()",
            _u(channel_id),
            seq,
        )

    # -- questions -----------------------------------------------------------
    async def insert_question(
        self,
        *,
        message_id: str,
        community_id: str,
        channel_id: str,
        asker_id: str,
        seq: int,
        mode: str,
        score: float,
        delay_s: int,
    ) -> bool:
        """Idempotent on message_id (a redelivered or re-polled message is a no-op)."""
        r = await self.pool.fetchval(
            "INSERT INTO qa.questions "
            "(message_id, community_id, channel_id, asker_id, seq, mode, detect_score, state, due_at) "
            "VALUES ($1, $2, $3, $4, $5, $6, $7, 'DETECTED', now() + make_interval(secs => $8)) "
            "ON CONFLICT (message_id) DO NOTHING RETURNING 1",
            _u(message_id),
            _u(community_id),
            _u(channel_id),
            _u(asker_id),
            seq,
            mode,
            score,
            float(delay_s),
        )
        return r is not None

    async def get_question(self, message_id: str) -> Question | None:
        r = await self.pool.fetchrow(f"SELECT {_Q_COLS} FROM qa.questions WHERE message_id = $1", _u(message_id))
        return _question(r) if r else None

    async def claim_due(self, *, limit: int = 20, lease_s: int = 120) -> list[Question]:
        """Due DETECTED rows, plus ANSWERING rows whose worker lease expired."""
        rows = await self.pool.fetch(
            f"UPDATE qa.questions q SET state = 'ANSWERING', attempts = q.attempts + 1, "
            "lease_until = now() + make_interval(secs => $2), updated_at = now(), version = q.version + 1 "
            "WHERE q.message_id IN (SELECT message_id FROM qa.questions "
            "  WHERE (state = 'DETECTED' OR (state = 'ANSWERING' AND lease_until < now())) AND due_at <= now() "
            "  ORDER BY due_at LIMIT $1 FOR UPDATE SKIP LOCKED) "
            f"RETURNING {', '.join('q.' + c.strip() for c in _Q_COLS.split(','))}",
            limit,
            float(lease_s),
        )
        return [_question(r) for r in rows]

    async def finish_question(self, message_id: str, state: str, reason: str | None = None) -> None:
        await self.pool.execute(
            "UPDATE qa.questions SET state = $2, skip_reason = $3, lease_until = NULL, updated_at = now(), "
            "version = version + 1 WHERE message_id = $1 AND state = 'ANSWERING'",
            _u(message_id),
            state,
            reason,
        )

    async def retry_question(self, message_id: str, backoff_s: int) -> None:
        await self.pool.execute(
            "UPDATE qa.questions SET state = 'DETECTED', lease_until = NULL, "
            "due_at = now() + make_interval(secs => $2), updated_at = now(), version = version + 1 "
            "WHERE message_id = $1 AND state = 'ANSWERING'",
            _u(message_id),
            float(backoff_s),
        )

    async def save_suggestion(self, s: NewSuggestion) -> Suggestion | None:
        """Suggestion + question SUGGESTED in one transaction; None when one exists."""
        async with self.pool.acquire() as conn, conn.transaction():
            r = await conn.fetchrow(
                "INSERT INTO qa.suggestions (id, message_id, community_id, channel_id, asker_id, mode, answer_md, "
                "confidence, evidence, card_ids, state, provider, model_id, prompt_version, input_tokens, "
                "output_tokens) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9::jsonb, $10::uuid[], 'DELIVERED', $11, "
                f"$12, $13, $14, $15) ON CONFLICT (message_id) DO NOTHING RETURNING {_S_COLS}",
                _u(s.id),
                _u(s.message_id),
                _u(s.community_id),
                _u(s.channel_id),
                _u(s.asker_id),
                s.mode,
                s.answer_md,
                s.confidence,
                json.dumps(s.evidence),
                [_u(c) for c in s.card_ids],
                s.provider,
                s.model_id,
                s.prompt_version,
                s.input_tokens,
                s.output_tokens,
            )
            if r is None:
                return None
            await conn.execute(
                "UPDATE qa.questions SET state = 'SUGGESTED', lease_until = NULL, updated_at = now(), "
                "version = version + 1 WHERE message_id = $1",
                _u(s.message_id),
            )
            return _suggestion(r)

    # -- suggestions -----------------------------------------------------------
    async def get_suggestion(self, suggestion_id: str) -> Suggestion | None:
        r = await self.pool.fetchrow(f"SELECT {_S_COLS} FROM qa.suggestions WHERE id = $1", _u(suggestion_id))
        return _suggestion(r) if r else None

    async def suggestion_for_message(self, message_id: str) -> Suggestion | None:
        r = await self.pool.fetchrow(f"SELECT {_S_COLS} FROM qa.suggestions WHERE message_id = $1", _u(message_id))
        return _suggestion(r) if r else None

    async def private_suggestions(
        self, asker_id: str, channel_id: str, since: datetime, limit: int = 20
    ) -> list[Suggestion]:
        """The asker's undelivered-to-the-channel cards, newest first."""
        rows = await self.pool.fetch(
            f"SELECT {_S_COLS} FROM qa.suggestions WHERE asker_id = $1 AND channel_id = $2 AND created_at > $3 "
            "AND state = 'DELIVERED' AND bot_message_id IS NULL ORDER BY created_at DESC LIMIT $4",
            _u(asker_id),
            _u(channel_id),
            since,
            limit,
        )
        return [_suggestion(r) for r in rows]

    async def mark_published(self, suggestion_id: str, bot_message_id: str, state: str) -> Suggestion | None:
        """Record the bot message (idempotent: the same id may be set twice)."""
        r = await self.pool.fetchrow(
            "UPDATE qa.suggestions SET bot_message_id = $2, state = $3, updated_at = now(), version = version + 1 "
            "WHERE id = $1 AND state <> 'RETRACTED' AND (bot_message_id IS NULL OR bot_message_id = $2) "
            f"RETURNING {_S_COLS}",
            _u(suggestion_id),
            _u(bot_message_id),
            state,
        )
        return _suggestion(r) if r else None

    async def mark_retracted(self, suggestion_id: str) -> Suggestion | None:
        r = await self.pool.fetchrow(
            "UPDATE qa.suggestions SET state = 'RETRACTED', updated_at = now(), version = version + 1 "
            f"WHERE id = $1 RETURNING {_S_COLS}",
            _u(suggestion_id),
        )
        return _suggestion(r) if r else None

    async def record_feedback(self, suggestion_id: str, user_id: str, verdict: str) -> int:
        """Upsert one verdict per user; returns the negative verdict count."""
        async with self.pool.acquire() as conn, conn.transaction():
            await conn.execute(
                "INSERT INTO qa.feedback (suggestion_id, user_id, verdict) VALUES ($1, $2, $3) "
                "ON CONFLICT (suggestion_id, user_id) DO UPDATE SET verdict = EXCLUDED.verdict, created_at = now()",
                _u(suggestion_id),
                _u(user_id),
                verdict,
            )
            n = await conn.fetchval(
                "SELECT count(*) FROM qa.feedback WHERE suggestion_id = $1 AND verdict IN ('NOT_HELPFUL', 'WRONG')",
                _u(suggestion_id),
            )
            return int(n or 0)

    # -- resolve / curation ----------------------------------------------------
    async def resolve(
        self,
        *,
        message_id: str,
        community_id: str,
        channel_id: str,
        asker_id: str,
        seq: int,
        answer_ids: Sequence[str],
    ) -> bool:
        """Mark RESOLVED (creating the question row for a human-answered message
        the detector skipped) and queue curation once. True when newly queued."""
        ids = [_u(a) for a in answer_ids]
        async with self.pool.acquire() as conn, conn.transaction():
            await conn.execute(
                "INSERT INTO qa.questions (message_id, community_id, channel_id, asker_id, seq, mode, detect_score, "
                "state, due_at, resolved_answer_ids) VALUES ($1, $2, $3, $4, $5, 'SUGGEST', 0, 'RESOLVED', now(), "
                "$6::uuid[]) ON CONFLICT (message_id) DO UPDATE SET state = 'RESOLVED', lease_until = NULL, "
                "resolved_answer_ids = EXCLUDED.resolved_answer_ids, updated_at = now(), "
                "version = qa.questions.version + 1",
                _u(message_id),
                _u(community_id),
                _u(channel_id),
                _u(asker_id),
                seq,
                ids,
            )
            r = await conn.fetchval(
                "INSERT INTO qa.curation_jobs (message_id, community_id, channel_id, answer_ids) "
                "VALUES ($1, $2, $3, $4::uuid[]) ON CONFLICT (message_id) DO NOTHING RETURNING 1",
                _u(message_id),
                _u(community_id),
                _u(channel_id),
                ids,
            )
            return r is not None

    async def claim_curation(self, *, limit: int = 5, lease_s: int = 300) -> list[CurationJob]:
        rows = await self.pool.fetch(
            "UPDATE qa.curation_jobs j SET attempts = j.attempts + 1, lease_until = now() + make_interval(secs => $2), "
            "updated_at = now() WHERE j.message_id IN (SELECT message_id FROM qa.curation_jobs "
            "  WHERE state = 'PENDING' AND (lease_until IS NULL OR lease_until < now()) "
            "  ORDER BY created_at LIMIT $1 FOR UPDATE SKIP LOCKED) "
            "RETURNING j.message_id, j.community_id, j.channel_id, j.answer_ids, j.attempts",
            limit,
            float(lease_s),
        )
        return [
            CurationJob(
                message_id=str(r["message_id"]),
                community_id=str(r["community_id"]),
                channel_id=str(r["channel_id"]),
                answer_ids=[str(a) for a in r["answer_ids"] or []],
                attempts=int(r["attempts"]),
            )
            for r in rows
        ]

    async def finish_curation(
        self, message_id: str, *, state: str, card_id: str | None = None, error: str | None = None
    ) -> None:
        await self.pool.execute(
            "UPDATE qa.curation_jobs SET state = $2, card_id = $3, last_error = $4, lease_until = NULL, "
            "updated_at = now() WHERE message_id = $1",
            _u(message_id),
            state,
            _u(card_id) if card_id else None,
            error,
        )

    async def release_curation(self, message_id: str, error: str) -> None:
        await self.pool.execute(
            "UPDATE qa.curation_jobs SET lease_until = now() + interval '60 seconds', last_error = $2, "
            "updated_at = now() WHERE message_id = $1",
            _u(message_id),
            error,
        )

    # -- knowledge cards -------------------------------------------------------
    async def insert_card(
        self,
        *,
        card_id: str,
        community_id: str,
        channel_id: str,
        title: str,
        question: str,
        answer_md: str,
        tags: list[str],
        sources: list[str],
        status: str,
        confidence: float | None,
        origin: str,
    ) -> Card:
        r = await self.pool.fetchrow(
            "INSERT INTO qa.knowledge_cards (id, community_id, channel_id, title, question_canonical, answer_md, "
            "tags, source_message_ids, status, confidence, origin) "
            f"VALUES ($1, $2, $3, $4, $5, $6, $7, $8::uuid[], $9, $10, $11) RETURNING {_C_COLS}",
            _u(card_id),
            _u(community_id),
            _u(channel_id),
            title,
            question,
            answer_md,
            tags,
            [_u(s) for s in sources],
            status,
            confidence,
            origin,
        )
        if r is None:
            raise RuntimeError("insert returned no row")
        return _card(r)

    async def merge_card(
        self,
        card_id: str,
        *,
        question: str,
        answer_md: str,
        tags: list[str],
        sources: list[str],
        status: str,
        confidence: float | None,
    ) -> Card | None:
        """New revision of a near-duplicate card (§3.4 step 4); sources accumulate.
        A card a moderator archived stays archived."""
        r = await self.pool.fetchrow(
            "UPDATE qa.knowledge_cards SET question_canonical = $2, answer_md = $3, "
            "tags = ARRAY(SELECT DISTINCT unnest(tags || $4::text[])), "
            "source_message_ids = ARRAY(SELECT DISTINCT unnest(source_message_ids || $5::uuid[])), "
            "status = CASE WHEN status = 'ARCHIVED' THEN status ELSE $6 END, confidence = $7, "
            "revision = revision + 1, updated_at = now(), version = version + 1 "
            f"WHERE id = $1 RETURNING {_C_COLS}",
            _u(card_id),
            question,
            answer_md,
            tags,
            [_u(s) for s in sources],
            status,
            confidence,
        )
        return _card(r) if r else None

    async def get_card(self, card_id: str) -> Card | None:
        r = await self.pool.fetchrow(f"SELECT {_C_COLS} FROM qa.knowledge_cards WHERE id = $1", _u(card_id))
        return _card(r) if r else None

    async def cards_by_ids(self, ids: Sequence[str]) -> dict[str, Card]:
        if not ids:
            return {}
        rows = await self.pool.fetch(
            f"SELECT {_C_COLS} FROM qa.knowledge_cards WHERE id = ANY($1::uuid[])", [_u(i) for i in ids]
        )
        return {str(r["id"]): _card(r) for r in rows}

    async def patch_card(
        self,
        card_id: str,
        *,
        expected_version: int,
        title: str | None,
        answer_md: str | None,
        tags: list[str] | None,
        status: str | None,
    ) -> Card:
        r = await self.pool.fetchrow(
            "UPDATE qa.knowledge_cards SET title = COALESCE($3, title), answer_md = COALESCE($4, answer_md), "
            "tags = COALESCE($5::text[], tags), status = COALESCE($6, status), "
            "revision = revision + CASE WHEN $3::text IS NULL AND $4::text IS NULL THEN 0 ELSE 1 END, "
            "updated_at = now(), version = version + 1 "
            f"WHERE id = $1 AND version = $2 RETURNING {_C_COLS}",
            _u(card_id),
            expected_version,
            title,
            answer_md,
            tags,
            status,
        )
        if r is None:
            raise VersionConflict
        return _card(r)

    async def set_cards_status(self, card_ids: Sequence[str], status: str, *, only_from: Sequence[str]) -> list[str]:
        if not card_ids:
            return []
        rows = await self.pool.fetch(
            "UPDATE qa.knowledge_cards SET status = $2, updated_at = now(), version = version + 1 "
            "WHERE id = ANY($1::uuid[]) AND status = ANY($3::text[]) RETURNING id",
            [_u(c) for c in card_ids],
            status,
            list(only_from),
        )
        return [str(r["id"]) for r in rows]

    async def list_cards(
        self,
        community_id: str,
        *,
        channel_ids: Sequence[str],
        statuses: Sequence[str],
        query: str | None,
        before: tuple[datetime, str] | None,
        limit: int,
    ) -> list[Card]:
        """Keyset page (updated_at DESC, id DESC) over cards of readable channels."""
        if not channel_ids:
            return []
        args: list[Any] = [_u(community_id), [_u(c) for c in channel_ids], list(statuses), limit]
        where = "community_id = $1 AND channel_id = ANY($2::uuid[]) AND status = ANY($3::text[])"
        if query:
            args.append("%" + query.replace("\\", "\\\\").replace("%", "\\%").replace("_", "\\_") + "%")
            where += f" AND (title ILIKE ${len(args)} OR question_canonical ILIKE ${len(args)})"
        if before:
            args.extend([before[0], _u(before[1])])
            where += f" AND (updated_at, id) < (${len(args) - 1}, ${len(args)})"
        rows = await self.pool.fetch(
            f"SELECT {_C_COLS} FROM qa.knowledge_cards WHERE {where} ORDER BY updated_at DESC, id DESC LIMIT $4",
            *args,
        )
        return [_card(r) for r in rows]

    # -- stats -----------------------------------------------------------------
    async def stats(self, community_id: str, start: datetime, end: datetime) -> Stats:
        cid = _u(community_id)
        async with self.pool.acquire() as conn:
            q = await conn.fetchrow(
                "SELECT count(*) AS total, "
                "count(*) FILTER (WHERE state = 'SUGGESTED') AS suggested, "
                "count(*) FILTER (WHERE state = 'ANSWERED_BY_HUMAN') AS by_human, "
                "count(*) FILTER (WHERE state = 'RESOLVED') AS resolved, "
                "count(*) FILTER (WHERE state = 'SKIPPED') AS skipped "
                "FROM qa.questions WHERE community_id = $1 AND created_at >= $2 AND created_at < $3",
                cid,
                start,
                end,
            )
            s = await conn.fetchrow(
                "SELECT count(DISTINCT s.id) FILTER (WHERE s.bot_message_id IS NOT NULL) AS public, "
                "count(f.*) FILTER (WHERE f.verdict = 'HELPFUL') AS helpful, "
                "count(f.*) FILTER (WHERE f.verdict IN ('NOT_HELPFUL', 'WRONG')) AS not_helpful "
                "FROM qa.suggestions s LEFT JOIN qa.feedback f ON f.suggestion_id = s.id "
                "WHERE s.community_id = $1 AND s.created_at >= $2 AND s.created_at < $3",
                cid,
                start,
                end,
            )
            c = await conn.fetchrow(
                "SELECT count(*) FILTER (WHERE status = 'PUBLISHED') AS published, "
                "count(*) FILTER (WHERE status IN ('NEEDS_REVIEW', 'STALE', 'DRAFT')) AS review "
                "FROM qa.knowledge_cards WHERE community_id = $1",
                cid,
            )
        if q is None or s is None or c is None:
            raise RuntimeError("aggregate returned no row")
        return Stats(
            questions=int(q["total"]),
            suggested=int(q["suggested"]),
            answered_by_human=int(q["by_human"]),
            resolved=int(q["resolved"]),
            skipped=int(q["skipped"]),
            public_replies=int(s["public"]),
            helpful=int(s["helpful"]),
            not_helpful=int(s["not_helpful"]),
            cards_published=int(c["published"]),
            cards_review=int(c["review"]),
        )
