"""Elasticsearch projection of knowledge cards (`glitch-qa-cards`, AI-3 §4).

One doc per card, routing = community_id. Postgres is the source of truth:
every hit is re-read from `qa.knowledge_cards` before use, so a stale doc can
never surface a card that is no longer PUBLISHED. The physical index name
carries the embedding model and dimensions; vectors of two models never mix.
"""

from __future__ import annotations

import logging
from collections.abc import Sequence
from dataclasses import dataclass
from typing import Any

from elasticsearch import AsyncElasticsearch, NotFoundError

log = logging.getLogger("qa.es")

CARDS_ALIAS = "glitch-qa-cards"


def cards_index_name(model_id: str, dims: int, version: int = 1) -> str:
    safe = "".join(c if c.isalnum() else "-" for c in model_id.lower()).strip("-")
    return f"glitch-qa-cards-v{version}-{safe}-{dims}"


def cards_body(shards: int, icu: bool, dims: int) -> dict[str, Any]:
    if icu:
        folded = {"type": "custom", "tokenizer": "icu_tokenizer", "filter": ["icu_folding", "lowercase"]}
    else:
        folded = {"type": "custom", "tokenizer": "standard", "filter": ["lowercase", "asciifolding"]}
    return {
        "settings": {
            "number_of_shards": shards,
            "number_of_replicas": 0,
            "analysis": {"analyzer": {"vi_folded": folded}},
        },
        "mappings": {
            "dynamic": "strict",
            "_routing": {"required": True},
            "properties": {
                "card_id": {"type": "keyword"},
                "community_id": {"type": "keyword"},
                "channel_id": {"type": "keyword"},
                "status": {"type": "keyword"},
                "text": {"type": "text", "analyzer": "vi_folded"},
                "embedding": {
                    "type": "dense_vector",
                    "dims": dims,
                    "index": True,
                    "similarity": "cosine",
                    "index_options": {"type": "int8_hnsw"},
                },
            },
        },
    }


@dataclass(frozen=True)
class CardHit:
    card_id: str
    score: float  # kNN: (1 + cos) / 2


class CardIndex:
    def __init__(self, es: AsyncElasticsearch, *, alias: str = CARDS_ALIAS) -> None:
        self.es = es
        self.alias = alias

    async def ensure(self, *, model_id: str, dims: int, shards: int) -> None:
        name = cards_index_name(model_id, dims)
        if await self.es.indices.exists(index=name):
            return
        icu = await self._has_icu()
        body = cards_body(shards, icu, dims)
        await self.es.indices.create(
            index=name,
            settings=body["settings"],
            mappings=body["mappings"],
            aliases={self.alias: {"is_write_index": True}},
        )
        log.info("created %s (icu=%s)", name, icu)

    async def _has_icu(self) -> bool:
        try:
            info = await self.es.nodes.info(metric="plugins")
        except Exception:
            return False
        for node in info.get("nodes", {}).values():
            if any(p.get("name") == "analysis-icu" for p in node.get("plugins", [])):
                return True
        return False

    async def ping(self) -> bool:
        try:
            return bool(await self.es.ping())
        except Exception:
            return False

    async def upsert(
        self,
        *,
        card_id: str,
        community_id: str,
        channel_id: str,
        status: str,
        text: str,
        embedding: list[float] | None,
    ) -> None:
        doc: dict[str, Any] = {
            "card_id": card_id,
            "community_id": community_id,
            "channel_id": channel_id,
            "status": status,
            "text": text,
        }
        if embedding is not None:  # without one the card is still found by BM25
            doc["embedding"] = embedding
        await self.es.index(index=self.alias, id=card_id, routing=community_id, document=doc, refresh="wait_for")

    async def set_status(self, card_id: str, community_id: str, status: str) -> None:
        try:
            await self.es.update(index=self.alias, id=card_id, routing=community_id, doc={"status": status})
        except NotFoundError:
            return

    async def search(
        self,
        *,
        community_id: str,
        channel_ids: Sequence[str],
        vector: list[float] | None,
        text: str,
        k: int = 3,
        statuses: Sequence[str] = ("PUBLISHED",),
    ) -> list[CardHit]:
        """kNN when a vector is available, BM25 otherwise; always filtered by
        community, channel scope (Q5) and status."""
        if not channel_ids:
            return []
        flt = [
            {"term": {"community_id": community_id}},
            {"terms": {"channel_id": list(channel_ids)}},
            {"terms": {"status": list(statuses)}},
        ]
        if vector is not None:
            resp = await self.es.search(
                index=self.alias,
                routing=community_id,
                knn={"field": "embedding", "query_vector": vector, "k": k, "num_candidates": 50, "filter": flt},
                source=False,
                size=k,
            )
        else:
            resp = await self.es.search(
                index=self.alias,
                routing=community_id,
                query={"bool": {"filter": flt, "must": [{"match": {"text": text[:500]}}]}},
                source=False,
                size=k,
            )
        # A BM25 score is not on the cosine scale: lexical hits count as evidence
        # but add no confidence support.
        return [
            CardHit(card_id=str(h["_id"]), score=float(h["_score"] or 0.0) if vector is not None else 0.0)
            for h in resp["hits"]["hits"]
        ]
