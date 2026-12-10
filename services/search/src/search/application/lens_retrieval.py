"""Lens retrieval (GL-ADR-067): BM25 and kNN over one channel, fused with RRF.

Both legs run at the same time with the same scope (community, channel,
sensitivity, source filters). The vector leg is optional: no embedder, an
embedder that fails, or a kNN error all fall back to BM25 alone, and the
outcome is counted in `search_lens_retrieval_total{mode}`. Lens re-checks
every hit afterwards, so fusion never widens what a user can read.
"""

from __future__ import annotations

import asyncio
import logging
from collections.abc import Awaitable, Callable, Sequence
from dataclasses import replace

from search import metrics
from search.adapters.es.lens import LensHit, LensIndex
from search.domain.fusion import rrf

log = logging.getLogger("search.lens")

LEXICAL_TOP = 40
KNN_K = 40
KNN_CANDIDATES = 200

EmbedQuery = Callable[[str], Awaitable[list[float] | None]]


class LensRetriever:
    def __init__(self, index: LensIndex, embed_query: EmbedQuery | None) -> None:
        self.index = index
        self.embed_query = embed_query if index.vector_field else None

    async def retrieve(
        self,
        q: str,
        *,
        community_id: str,
        channel_id: str,
        source_ids: Sequence[str] | None,
        sensitivities: Sequence[str],
        excluded_source_ids: Sequence[str],
        k: int,
    ) -> tuple[list[LensHit], str]:
        """Top `k` hits and the mode used: hybrid, lexical (no embedder) or
        lexical_fallback (the vector leg failed)."""
        lexical = asyncio.create_task(
            self.index.search(
                q,
                community_id=community_id,
                channel_id=channel_id,
                source_ids=source_ids,
                sensitivities=sensitivities,
                excluded_source_ids=excluded_source_ids,
                size=max(k, LEXICAL_TOP),
            )
        )
        try:
            return await self._fused(
                lexical, q, community_id, channel_id, source_ids, sensitivities, excluded_source_ids, k
            )
        finally:
            if not lexical.done():
                lexical.cancel()

    async def _fused(
        self,
        lexical: asyncio.Task[list[LensHit]],
        q: str,
        community_id: str,
        channel_id: str,
        source_ids: Sequence[str] | None,
        sensitivities: Sequence[str],
        excluded_source_ids: Sequence[str],
        k: int,
    ) -> tuple[list[LensHit], str]:
        if self.embed_query is None:
            hits = (await lexical)[:k]
            metrics.lens_retrieval.labels(mode="lexical").inc()
            return hits, "lexical"
        try:
            vec = await self.embed_query(q)
            semantic = (
                None
                if vec is None
                else await self.index.knn(
                    vec,
                    community_id=community_id,
                    channel_id=channel_id,
                    source_ids=source_ids,
                    sensitivities=sensitivities,
                    excluded_source_ids=excluded_source_ids,
                    k=KNN_K,
                    num_candidates=KNN_CANDIDATES,
                )
            )
        except Exception as e:  # never fail an ask because the vector leg did
            log.warning("lens knn failed; lexical only", extra={"error": type(e).__name__})
            semantic = None
        bm25 = await lexical
        if semantic is None:
            metrics.lens_retrieval.labels(mode="lexical_fallback").inc()
            return bm25[:k], "lexical_fallback"
        metrics.lens_retrieval.labels(mode="hybrid").inc()
        return fuse(bm25, semantic, k), "hybrid"


def fuse(bm25: Sequence[LensHit], semantic: Sequence[LensHit], k: int) -> list[LensHit]:
    """RRF (k=60) by chunk doc id; the hit keeps its fields, the score becomes the RRF score."""
    by_id: dict[str, LensHit] = {}
    for h in (*bm25, *semantic):
        by_id.setdefault(h.doc_id, h)
    fused = rrf([h.doc_id for h in bm25], [h.doc_id for h in semantic])
    return [replace(by_id[doc_id], score=score) for doc_id, score in fused[:k]]
