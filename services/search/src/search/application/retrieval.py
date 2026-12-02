"""Hybrid retrieval with two ACL layers (search §6.2/§6.3). Deterministic code,
no model in the loop except the query embedding.

1. BM25 over messages (top 40) ‖ embed(question) → kNN over chunks (k=40/200),
   both restricted to the caller's AI-allowed channels and the time range.
2. Lexical hits are mapped onto the chunks that contain them; RRF (k=60).
3. Second ACL layer on the candidates' channels, then hydration from
   Messaging (deleted / non-VISIBLE lines dropped, text rebuilt fresh).

If embeddings are unavailable (model down, not yet chunked), retrieval
degrades to lexical-only windows instead of failing.
"""

from __future__ import annotations

import asyncio
import contextlib
import hashlib
import json
import logging
from collections.abc import Sequence
from dataclasses import dataclass, field

from redis.asyncio import Redis

from glitch_ai.clients.messaging import MessageReader, MessageRow
from glitch_ai.providers.errors import ProviderError
from glitch_ai.providers.registry import ResilientEmbedding
from glitch_ai.telemetry import metrics
from search.adapters.es.index import ChunkHit, EsIndex, LexicalHit, MessageFilter
from search.application.acl import Acl
from search.application.hydrate import render_rows
from search.domain.fusion import rrf
from search.domain.timeparse import TimeRange

log = logging.getLogger("search.retrieval")

LEXICAL_TOP = 40
KNN_K = 40
KNN_CANDIDATES = 200
# ES cosine _score = (1 + cos) / 2; below ~0.72 (cos 0.44) a window is noise.
KNN_MIN_SCORE = 0.72
EMBED_CACHE_TTL_S = 24 * 3600


@dataclass(frozen=True)
class Evidence:
    ref: str
    channel_id: str
    message_ids: tuple[str, ...]
    anchor_message_id: str
    anchor_seq: int
    created_at: str
    text: str
    score: float
    chunk_id: str | None = None
    rows: tuple[MessageRow, ...] = field(default=(), repr=False)


@dataclass(frozen=True)
class RetrieveResult:
    evidence: list[Evidence]
    lexical_hits: list[LexicalHit]
    semantic: bool


@dataclass(frozen=True)
class _Candidate:
    key: str
    channel_id: str
    message_ids: tuple[str, ...]
    anchor: str
    chunk_id: str | None


class Retriever:
    def __init__(
        self, index: EsIndex, acl: Acl, messages: MessageReader, redis: Redis, embedder: ResilientEmbedding | None
    ) -> None:
        self.index = index
        self.acl = acl
        self.messages = messages
        self.redis = redis
        self.embedder = embedder

    async def _embed_query(self, q: str) -> list[float] | None:
        if self.embedder is None:
            return None
        key = f"emb:q:{self.embedder.model_id}:{hashlib.sha256(q.encode()).hexdigest()}"
        try:
            cached = await self.redis.get(key)
        except Exception:
            cached = None
        if cached:
            metrics.cache.labels(cache="query_embedding", outcome="hit").inc()
            vec: list[float] = json.loads(cached)
            return vec
        metrics.cache.labels(cache="query_embedding", outcome="miss").inc()
        try:
            vec = (await self.embedder.embed([q], "query"))[0]
        except ProviderError:
            log.warning("query embedding unavailable; lexical only")
            return None
        with contextlib.suppress(Exception):  # cache write is best effort
            await self.redis.set(key, json.dumps(vec), ex=EMBED_CACHE_TTL_S)
        return vec

    async def _semantic(
        self, q: str, community_id: str, channels: Sequence[str], tr: TimeRange | None
    ) -> list[ChunkHit]:
        vec = await self._embed_query(q)
        if vec is None:
            return []
        hits = await self.index.knn_chunks(
            vec,
            community_id,
            channels,
            k=KNN_K,
            num_candidates=KNN_CANDIDATES,
            time_from=tr.start.isoformat() if tr else None,
            time_to=tr.end.isoformat() if tr else None,
        )
        return [h for h in hits if h.score >= KNN_MIN_SCORE]

    async def lexical(
        self, q: str, community_id: str, channels: Sequence[str], tr: TimeRange | None, size: int = LEXICAL_TOP
    ) -> list[LexicalHit]:
        f = MessageFilter(
            community_id=community_id,
            channel_ids=list(channels),
            time_from=tr.start.isoformat() if tr else None,
            time_to=tr.end.isoformat() if tr else None,
        )
        return await self.index.search_messages(q, f, size=size, highlight=False)

    async def retrieve(
        self,
        *,
        user_id: str,
        community_id: str,
        query: str,
        channels: Sequence[str],
        time_range: TimeRange | None,
        k: int = 8,
        semantic: bool = True,
    ) -> RetrieveResult:
        if not channels:
            return RetrieveResult([], [], False)
        lex_task = self.lexical(query, community_id, channels, time_range)
        if semantic:
            lex, sem = await asyncio.gather(lex_task, self._semantic(query, community_id, channels, time_range))
        else:
            lex, sem = await lex_task, []

        # Map lexical hits onto their windows (chunks exist only with AI consent).
        by_msg = await self.index.chunks_for_messages(community_id, [h.message_id for h in lex]) if semantic else {}
        candidates: dict[str, _Candidate] = {}
        lex_rank: list[str] = []
        for h in lex:
            ch = by_msg.get(h.message_id)
            if ch is not None:
                key = ch.chunk_id
                candidates.setdefault(
                    key, _Candidate(key, ch.channel_id, tuple(ch.message_ids), h.message_id, ch.chunk_id)
                )
            else:
                key = f"m:{h.message_id}"
                candidates.setdefault(key, _Candidate(key, h.channel_id, (h.message_id,), h.message_id, None))
            lex_rank.append(key)
        sem_rank: list[str] = []
        for c in sem:
            candidates.setdefault(
                c.chunk_id,
                _Candidate(
                    c.chunk_id, c.channel_id, tuple(c.message_ids), c.anchor_message_id or c.message_ids[0], c.chunk_id
                ),
            )
            sem_rank.append(c.chunk_id)

        fused = rrf(lex_rank, sem_rank)[: k * 2]
        if not fused:
            return RetrieveResult([], lex, bool(sem))
        picked = [(candidates[key], score) for key, score in fused]

        # Layer 2: fresh permission check for exactly these channels.
        allowed = await self.acl.recheck(user_id, sorted({c.channel_id for c, _ in picked}))
        picked = [(c, s) for c, s in picked if c.channel_id in allowed]
        if not picked:
            return RetrieveResult([], [h for h in lex if h.channel_id in allowed], bool(sem))

        rows = await self.messages.batch_get([m for c, _ in picked for m in c.message_ids])
        evidence: list[Evidence] = []
        for cand, score in picked:
            visible = [
                rows[m]
                for m in cand.message_ids
                if m in rows and rows[m].visible and rows[m].channel_id == cand.channel_id
            ]
            if not visible:
                continue
            anchor = rows.get(cand.anchor)
            if anchor is None or not anchor.visible:
                anchor = max(visible, key=lambda r: len(r.body or ""))
            evidence.append(
                Evidence(
                    ref=f"E{len(evidence) + 1}",
                    channel_id=cand.channel_id,
                    message_ids=tuple(r.id for r in visible),
                    anchor_message_id=anchor.id,
                    anchor_seq=anchor.seq,
                    created_at=anchor.created_at,
                    text=render_rows(visible),
                    score=round(score, 5),
                    chunk_id=cand.chunk_id,
                    rows=tuple(visible),
                )
            )
            if len(evidence) >= k:
                break
        return RetrieveResult(evidence, [h for h in lex if h.channel_id in allowed], bool(sem))
