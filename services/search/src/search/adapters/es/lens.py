"""Lens chunks projection (AI-9, GL-ADR-066, contracts/events-lens.md).

`glitch-lens-chunks` (alias): one doc per Lens chunk, BM25 only (V1),
routing=community_id. Doc id is `<artifact_id>:<ordinal>`: an artifact id is
unique per version, so re-delivery rewrites the same docs and an older
version never overwrites a newer one (Lens answers 409 for it, and the
consumer skips). Text comes from Lens over the internal API, never from the
event.
"""

from __future__ import annotations

from collections.abc import Sequence
from dataclasses import dataclass
from typing import Any

from elasticsearch import AsyncElasticsearch, NotFoundError

from search.adapters.es.index import _analysis

LENS_ALIAS = "glitch-lens-chunks"
LENS_INDEX = "glitch-lens-chunks-v1"


def lens_body(shards: int, icu: bool) -> dict[str, Any]:
    return {
        "settings": {"number_of_shards": shards, "number_of_replicas": 0, "analysis": _analysis(icu)},
        "mappings": {
            "dynamic": "strict",
            "_routing": {"required": True},
            "properties": {
                "artifact_id": {"type": "keyword"},
                "artifact_version": {"type": "long"},
                "ordinal": {"type": "integer"},
                "source_id": {"type": "keyword"},
                "source": {"type": "keyword"},
                "community_id": {"type": "keyword"},
                "channel_id": {"type": "keyword"},
                "sensitivity": {"type": "keyword"},
                "anchor": {"type": "keyword"},
                "path": {"type": "keyword"},
                "commit": {"type": "keyword"},
                "title": {"type": "text", "analyzer": "vi_folded"},
                "text": {"type": "text", "analyzer": "vi_folded"},
            },
        },
    }


@dataclass(frozen=True)
class LensChunkDoc:
    artifact_id: str
    artifact_version: int
    ordinal: int
    source_id: str
    source: str
    community_id: str
    channel_id: str
    sensitivity: str
    anchor: str
    path: str
    commit: str | None
    title: str
    text: str


@dataclass(frozen=True)
class LensHit:
    artifact_id: str
    artifact_version: int
    source_id: str
    source: str
    channel_id: str
    sensitivity: str
    anchor: str
    path: str
    commit: str | None
    title: str
    text: str
    score: float


class LensIndex:
    def __init__(self, es: AsyncElasticsearch, *, alias: str = LENS_ALIAS) -> None:
        self.es = es
        self.alias = alias

    async def upsert(self, docs: Sequence[LensChunkDoc]) -> None:
        if not docs:
            return
        ops: list[dict[str, Any]] = []
        for d in docs:
            ops.append(
                {"index": {"_index": self.alias, "_id": f"{d.artifact_id}:{d.ordinal}", "routing": d.community_id}}
            )
            ops.append(
                {
                    "artifact_id": d.artifact_id,
                    "artifact_version": d.artifact_version,
                    "ordinal": d.ordinal,
                    "source_id": d.source_id,
                    "source": d.source,
                    "community_id": d.community_id,
                    "channel_id": d.channel_id,
                    "sensitivity": d.sensitivity,
                    "anchor": d.anchor,
                    "path": d.path,
                    "commit": d.commit,
                    "title": d.title,
                    "text": d.text,
                }
            )
        resp = await self.es.bulk(operations=ops, refresh=False)
        if resp.get("errors"):
            raise RuntimeError("lens chunk bulk upsert partially failed")

    async def delete_by(self, community_id: str, field: str, values: Sequence[str]) -> None:
        """Delete every chunk whose `field` is one of `values` (artifact_id, source_id, channel_id)."""
        if not values:
            return
        try:
            await self.es.delete_by_query(
                index=self.alias,
                routing=community_id,
                conflicts="proceed",
                refresh=True,
                query={
                    "bool": {"filter": [{"term": {"community_id": community_id}}, {"terms": {field: list(values)}}]}
                },
            )
        except NotFoundError:
            return

    async def search(
        self,
        q: str,
        *,
        community_id: str,
        channel_id: str,
        source_ids: Sequence[str] | None,
        sensitivities: Sequence[str],
        size: int,
        excluded_source_ids: Sequence[str] = (),
    ) -> list[LensHit]:
        """BM25 over one channel. `source_ids` (legacy) limits to a whitelist;
        `excluded_source_ids` drops sources Lens no longer serves. Lens re-checks
        every hit, so this filter only saves result slots."""
        if (source_ids is not None and not source_ids) or not sensitivities:
            return []
        filters: list[dict[str, Any]] = [
            {"term": {"community_id": community_id}},
            {"term": {"channel_id": channel_id}},
            {"terms": {"sensitivity": list(sensitivities)}},
        ]
        if source_ids is not None:
            filters.append({"terms": {"source_id": list(source_ids)}})
        query: dict[str, Any] = {
            "filter": filters,
            "must": [{"multi_match": {"query": q, "fields": ["text^2", "title"], "operator": "or"}}],
        }
        if excluded_source_ids:
            query["must_not"] = [{"terms": {"source_id": list(excluded_source_ids)}}]
        body: dict[str, Any] = {
            "query": {"bool": query},
            "size": size,
            "track_total_hits": False,
        }
        try:
            resp = await self.es.search(index=self.alias, routing=community_id, **body)
        except NotFoundError:
            return []
        out: list[LensHit] = []
        for h in resp["hits"]["hits"]:
            s = h["_source"]
            out.append(
                LensHit(
                    artifact_id=s["artifact_id"],
                    artifact_version=int(s["artifact_version"]),
                    source_id=s["source_id"],
                    source=s["source"],
                    channel_id=s["channel_id"],
                    sensitivity=s["sensitivity"],
                    anchor=s.get("anchor", ""),
                    path=s.get("path", ""),
                    commit=s.get("commit"),
                    title=s.get("title", ""),
                    text=s.get("text", ""),
                    score=float(h.get("_score") or 0.0),
                )
            )
        return out
