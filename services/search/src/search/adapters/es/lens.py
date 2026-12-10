"""Lens chunks projection (AI-9, GL-ADR-066, contracts/events-lens.md).

`glitch-lens-chunks` (alias): one doc per Lens chunk, routing=community_id.
Hybrid (GL-ADR-067): the embedding lives in a field named after the model
(`emb_<model>_<dims>`, see `lens_vector_field`), added in place with
put_mapping. Two models never share a field, so a model change adds a new
field and a backfill instead of an index swap. A doc may lack the vector for
a while (embedder down); `missing_vectors` + `set_vectors` fill it later, and
retrieval falls back to BM25 for it. Doc id is `<artifact_id>:<ordinal>`: an artifact id is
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


# Purge retries when the vector backfill touched a doc between the
# delete_by_query snapshot and the delete (version conflict).
DELETE_ATTEMPTS = 5


def lens_vector_field(model_id: str, dims: int) -> str:
    safe = "".join(c if c.isalnum() else "_" for c in model_id.lower()).strip("_")
    return f"emb_{safe}_{dims}"


def vector_mapping(dims: int) -> dict[str, Any]:
    return {
        "type": "dense_vector",
        "dims": dims,
        "index": True,
        "similarity": "cosine",
        "index_options": {"type": "int8_hnsw"},
    }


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
    ordinal: int = 0

    @property
    def doc_id(self) -> str:
        return f"{self.artifact_id}:{self.ordinal}"


@dataclass(frozen=True)
class MissingVector:
    doc_id: str
    community_id: str
    text: str


class LensIndex:
    def __init__(
        self, es: AsyncElasticsearch, *, alias: str = LENS_ALIAS, vector_field: str | None = None, dims: int = 0
    ) -> None:
        self.es = es
        self.alias = alias
        self.vector_field = vector_field
        self.dims = dims

    async def ensure_vector_field(self) -> bool:
        """Add the model's vector field to the index behind the alias (idempotent).
        True when the mapping was changed."""
        if self.vector_field is None:
            return False
        mapping = await self.es.indices.get_mapping(index=self.alias)
        changed = False
        for name, body in mapping.items():
            props = body.get("mappings", {}).get("properties", {})
            if self.vector_field in props:
                continue
            await self.es.indices.put_mapping(index=name, properties={self.vector_field: vector_mapping(self.dims)})
            changed = True
        return changed

    async def upsert(self, docs: Sequence[LensChunkDoc], vectors: Sequence[Sequence[float]] | None = None) -> None:
        """Index chunks; `vectors` (same order as `docs`) when the embedder answered."""
        if not docs:
            return
        if vectors is not None and (self.vector_field is None or len(vectors) != len(docs)):
            raise ValueError("vectors need a vector field and one vector per doc")
        ops: list[dict[str, Any]] = []
        for i, d in enumerate(docs):
            ops.append(
                {"index": {"_index": self.alias, "_id": f"{d.artifact_id}:{d.ordinal}", "routing": d.community_id}}
            )
            src: dict[str, Any] = {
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
            if vectors is not None and self.vector_field is not None:
                src[self.vector_field] = list(vectors[i])
            ops.append(src)
        resp = await self.es.bulk(operations=ops, refresh=False)
        if resp.get("errors"):
            raise RuntimeError("lens chunk bulk upsert partially failed")

    async def missing_vectors(self, size: int) -> list[MissingVector]:
        """Chunks without the current model's vector (backfill), oldest ids first."""
        if self.vector_field is None:
            return []
        try:
            resp = await self.es.search(
                index=self.alias,
                size=size,
                query={"bool": {"must_not": [{"exists": {"field": self.vector_field}}]}},
                source_includes=["community_id", "text"],
                sort=[{"artifact_id": "asc"}, {"ordinal": "asc"}],
                track_total_hits=False,
            )
        except NotFoundError:
            return []
        return [
            MissingVector(doc_id=h["_id"], community_id=h["_source"]["community_id"], text=h["_source"].get("text", ""))
            for h in resp["hits"]["hits"]
        ]

    async def count_missing(self) -> int:
        if self.vector_field is None:
            return 0
        try:
            resp = await self.es.count(
                index=self.alias, query={"bool": {"must_not": [{"exists": {"field": self.vector_field}}]}}
            )
        except NotFoundError:
            return 0
        return int(resp["count"])

    async def set_vectors(self, items: Sequence[tuple[MissingVector, Sequence[float]]]) -> int:
        """Partial update of the vector field. A doc deleted meanwhile (purge,
        supersede) is skipped, never recreated. Returns the number updated."""
        if not items or self.vector_field is None:
            return 0
        ops: list[dict[str, Any]] = []
        for m, vec in items:
            ops.append({"update": {"_index": self.alias, "_id": m.doc_id, "routing": m.community_id}})
            ops.append({"doc": {self.vector_field: list(vec)}})
        resp = await self.es.bulk(operations=ops, refresh=False)
        done = 0
        for item in resp.get("items", []):
            r = item.get("update", {})
            status = int(r.get("status", 500))
            if status < 300:
                done += 1
            elif status != 404:
                raise RuntimeError("lens vector bulk update partially failed")
        return done

    async def delete_by(self, community_id: str, field: str, values: Sequence[str]) -> None:
        """Delete every chunk whose `field` is one of `values` (artifact_id, source_id, channel_id).

        delete_by_query works from a snapshot: a doc the vector backfill
        updated after the snapshot is a version conflict and would be skipped,
        leaving purged content behind. So conflicts are retried until none is
        left; if they persist, or a shard fails, this raises and the event is
        redelivered instead of acked."""
        if not values:
            return
        query = {"bool": {"filter": [{"term": {"community_id": community_id}}, {"terms": {field: list(values)}}]}}
        for _ in range(DELETE_ATTEMPTS):
            try:
                resp = await self.es.delete_by_query(
                    index=self.alias, routing=community_id, conflicts="proceed", refresh=True, query=query
                )
            except NotFoundError:
                return
            if resp.get("failures"):
                raise RuntimeError("lens delete_by_query had shard failures")
            if not int(resp.get("version_conflicts", 0) or 0):
                return
        raise RuntimeError("lens delete_by_query still had version conflicts")

    @staticmethod
    def _scope(
        community_id: str,
        channel_id: str,
        source_ids: Sequence[str] | None,
        sensitivities: Sequence[str],
        excluded_source_ids: Sequence[str],
    ) -> dict[str, Any] | None:
        """The channel scope shared by BM25 and kNN; None when nothing can match."""
        if (source_ids is not None and not source_ids) or not sensitivities:
            return None
        filters: list[dict[str, Any]] = [
            {"term": {"community_id": community_id}},
            {"term": {"channel_id": channel_id}},
            {"terms": {"sensitivity": list(sensitivities)}},
        ]
        if source_ids is not None:
            filters.append({"terms": {"source_id": list(source_ids)}})
        scope: dict[str, Any] = {"filter": filters}
        if excluded_source_ids:
            scope["must_not"] = [{"terms": {"source_id": list(excluded_source_ids)}}]
        return scope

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
        scope = self._scope(community_id, channel_id, source_ids, sensitivities, excluded_source_ids)
        if scope is None:
            return []
        query = {**scope, "must": [{"multi_match": {"query": q, "fields": ["text^2", "title"], "operator": "or"}}]}
        return await self._run(community_id, {"query": {"bool": query}, "size": size})

    async def knn(
        self,
        vector: Sequence[float],
        *,
        community_id: str,
        channel_id: str,
        source_ids: Sequence[str] | None,
        sensitivities: Sequence[str],
        k: int,
        num_candidates: int,
        excluded_source_ids: Sequence[str] = (),
    ) -> list[LensHit]:
        """Approximate kNN on the model's vector field, same scope as `search`
        (the filter runs inside the HNSW walk, so k results stay in scope).
        Chunks still without a vector are simply not candidates."""
        if self.vector_field is None:
            return []
        scope = self._scope(community_id, channel_id, source_ids, sensitivities, excluded_source_ids)
        if scope is None:
            return []
        body = {
            "knn": {
                "field": self.vector_field,
                "query_vector": list(vector),
                "k": k,
                "num_candidates": num_candidates,
                "filter": {"bool": scope},
            },
            "size": k,
        }
        return await self._run(community_id, body)

    async def _run(self, community_id: str, body: dict[str, Any]) -> list[LensHit]:
        excludes = [self.vector_field] if self.vector_field else []
        try:
            resp = await self.es.search(
                index=self.alias, routing=community_id, track_total_hits=False, source_excludes=excludes, **body
            )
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
                    ordinal=int(s.get("ordinal", 0)),
                )
            )
        return out
