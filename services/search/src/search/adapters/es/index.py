"""Elasticsearch projections (search §2).

- `glitch-messages` (alias): one doc per message, BM25, routing=community_id
  so every query touches one shard. Writes use external versioning:
  content_revision*2 for index, TOMBSTONE_VERSION for deletes. A delete is
  terminal, so a late or duplicated index event can never resurrect it
  (F-018); soft tombstones are used because ES forgets real deletes after
  index.gc_deletes (~60s).
- `glitch-chunks` (alias): conversation windows with int8_hnsw vectors. The
  physical name carries model + dims; vectors of two models never mix.
"""

from __future__ import annotations

import asyncio
import contextlib
import logging
from collections.abc import Sequence
from dataclasses import dataclass
from typing import Any

from elasticsearch import AsyncElasticsearch, NotFoundError

from search.domain.highlight import HL_POST, HL_PRE

log = logging.getLogger("search.es")

MESSAGES_ALIAS = "glitch-messages"
MESSAGES_INDEX = "glitch-messages-v1"
CHUNKS_ALIAS = "glitch-chunks"
TOMBSTONE_VERSION = 2**62


def chunks_index_name(model_id: str, dims: int, version: int = 1) -> str:
    safe = "".join(c if c.isalnum() else "-" for c in model_id.lower()).strip("-")
    return f"glitch-chunks-v{version}-{safe}-{dims}"


def _analysis(icu: bool) -> dict[str, Any]:
    if icu:
        folded = {"type": "custom", "tokenizer": "icu_tokenizer", "filter": ["icu_folding", "lowercase"]}
    else:
        folded = {"type": "custom", "tokenizer": "standard", "filter": ["lowercase", "asciifolding"]}
    return {"analyzer": {"vi_folded": folded}}


def messages_body(shards: int, icu: bool) -> dict[str, Any]:
    return {
        "settings": {"number_of_shards": shards, "number_of_replicas": 0, "analysis": _analysis(icu)},
        "mappings": {
            "dynamic": "strict",
            "_routing": {"required": True},
            "properties": {
                "message_id": {"type": "keyword"},
                "community_id": {"type": "keyword"},
                "channel_id": {"type": "keyword"},
                "thread_root_id": {"type": "keyword"},
                "seq": {"type": "long"},
                "author_id": {"type": "keyword"},
                "kind": {"type": "keyword"},
                "status": {"type": "keyword"},
                "has_attachment": {"type": "boolean"},
                "created_at": {"type": "date"},
                "content_revision": {"type": "long"},
                "body": {
                    "type": "text",
                    "analyzer": "vi_folded",
                    "fields": {"exact": {"type": "text", "analyzer": "standard"}},
                },
            },
        },
    }


def chunks_body(shards: int, icu: bool, dims: int) -> dict[str, Any]:
    return {
        "settings": {"number_of_shards": shards, "number_of_replicas": 0, "analysis": _analysis(icu)},
        "mappings": {
            "dynamic": "strict",
            "_routing": {"required": True},
            # The vector lives in the kNN index; a second copy as JSON text in
            # _source took more than half of the disk and nothing reads it. The
            # price: a new index is filled from Messaging, not from this one.
            "_source": {"excludes": ["embedding"]},
            "properties": {
                "chunk_id": {"type": "keyword"},
                "community_id": {"type": "keyword"},
                "channel_id": {"type": "keyword"},
                "thread_root_id": {"type": "keyword"},
                "seq_from": {"type": "long"},
                "seq_to": {"type": "long"},
                "message_ids": {"type": "keyword"},
                "anchor_message_id": {"type": "keyword"},
                "author_ids": {"type": "keyword"},
                "time_from": {"type": "date"},
                "time_to": {"type": "date"},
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
class MessageDoc:
    message_id: str
    community_id: str
    channel_id: str
    seq: int
    author_id: str | None
    body: str
    created_at: str
    content_revision: int
    thread_root_id: str | None = None
    kind: str = "TEXT"
    has_attachment: bool = False


@dataclass(frozen=True)
class Tombstone:
    message_id: str
    community_id: str
    channel_id: str
    seq: int


@dataclass(frozen=True)
class ChunkDoc:
    chunk_id: str
    community_id: str
    channel_id: str
    thread_root_id: str | None
    seq_from: int
    seq_to: int
    message_ids: Sequence[str]
    anchor_message_id: str
    author_ids: Sequence[str]
    time_from: str
    time_to: str
    text: str
    embedding: Sequence[float]


@dataclass(frozen=True)
class LexicalHit:
    message_id: str
    channel_id: str
    seq: int
    author_id: str | None
    created_at: str
    thread_root_id: str | None
    body: str
    highlight: str | None
    score: float
    sort: list[Any]


@dataclass(frozen=True)
class ChunkHit:
    chunk_id: str
    channel_id: str
    thread_root_id: str | None
    message_ids: list[str]
    anchor_message_id: str
    seq_from: int
    seq_to: int
    time_from: str
    text: str
    score: float


@dataclass(frozen=True)
class MessageFilter:
    community_id: str
    channel_ids: Sequence[str]
    author_id: str | None = None
    time_from: str | None = None
    time_to: str | None = None
    has_attachment: bool | None = None


class EsIndex:
    def __init__(self, es: AsyncElasticsearch, *, chunks_alias: str = CHUNKS_ALIAS) -> None:
        self.es = es
        self.chunks_alias = chunks_alias

    # ---- setup ---------------------------------------------------------
    async def has_icu(self) -> bool:
        info = await self.es.nodes.info(metric="plugins")
        for node in info.get("nodes", {}).values():
            if any(p.get("name") == "analysis-icu" for p in node.get("plugins", [])):
                return True
        return False

    async def ensure_index(self, name: str, alias: str, body: dict[str, Any]) -> bool:
        """Create `name` with `alias` if missing. Returns True when created."""
        # The alias may already point at a compacted copy with another name.
        if await self.es.indices.exists(index=name) or await self.es.indices.exists_alias(name=alias):
            return False
        await self.es.indices.create(
            index=name, settings=body["settings"], mappings=body["mappings"], aliases={alias: {"is_write_index": True}}
        )
        return True

    async def compact_chunks(self, body: dict[str, Any], poll_s: float = 2.0) -> dict[str, Any]:
        """Move an older chunk index, which kept vectors in _source, to one that does not.

        Writes are blocked while copying (the chunker backs off and retries),
        searches keep using the old index, and the alias moves in one step only
        after both hold the same number of windows. Chunk ids do not change.
        """
        old = next(iter(await self.es.indices.get_alias(name=self.chunks_alias)))
        mapping = (await self.es.indices.get_mapping(index=old))[old]["mappings"]
        if "embedding" in mapping.get("_source", {}).get("excludes", []):
            return {"index": old, "moved": 0}
        new = f"{old}-compact"
        if not await self.es.indices.exists(index=new):
            await self.es.indices.create(index=new, settings=body["settings"], mappings=body["mappings"])
        await self.es.indices.put_settings(index=old, settings={"index.blocks.write": True})
        try:
            await self.es.indices.refresh(index=old)
            started = await self.es.reindex(
                source={"index": old, "size": 200}, dest={"index": new}, wait_for_completion=False
            )
            while True:
                task = await self.es.tasks.get(task_id=started["task"])
                if task["completed"]:
                    break
                await asyncio.sleep(poll_s)
            if task.get("error") or task["response"]["failures"]:
                raise RuntimeError("copying the chunk index failed")
            await self.es.indices.refresh(index=new)
            want = (await self.es.count(index=old))["count"]
            got = (await self.es.count(index=new))["count"]
            if want != got:
                raise RuntimeError(f"the copy holds {got} windows instead of {want}")
            await self.es.indices.update_aliases(
                actions=[
                    {"add": {"index": new, "alias": self.chunks_alias, "is_write_index": True}},
                    {"remove_index": {"index": old}},
                ]
            )
        except BaseException:
            with contextlib.suppress(Exception):
                await self.es.indices.put_settings(index=old, settings={"index.blocks.write": None})
            raise
        return {"index": new, "moved": got}

    async def ping(self) -> bool:
        try:
            return bool(await self.es.ping())
        except Exception:
            return False

    # ---- writes ----------------------------------------------------------
    async def bulk(self, ops: list[dict[str, Any]]) -> list[bool]:
        """Run _bulk; per-op success. A 409 version conflict counts as success
        (a newer or terminal version is already there)."""
        if not ops:
            return []
        resp = await self.es.bulk(operations=ops, refresh=False)
        out: list[bool] = []
        for item in resp["items"]:
            r = next(iter(item.values()))
            status = int(r.get("status", 500))
            out.append(status < 300 or status in (404, 409))
        return out

    @staticmethod
    def index_message_ops(doc: MessageDoc) -> list[dict[str, Any]]:
        return [
            {
                "index": {
                    "_index": MESSAGES_ALIAS,
                    "_id": doc.message_id,
                    "routing": doc.community_id,
                    "version": doc.content_revision * 2,
                    "version_type": "external",
                }
            },
            {
                "message_id": doc.message_id,
                "community_id": doc.community_id,
                "channel_id": doc.channel_id,
                "thread_root_id": doc.thread_root_id,
                "seq": doc.seq,
                "author_id": doc.author_id,
                "kind": doc.kind,
                "status": "active",
                "has_attachment": doc.has_attachment,
                "created_at": doc.created_at,
                "content_revision": doc.content_revision,
                "body": doc.body,
            },
        ]

    @staticmethod
    def tombstone_ops(t: Tombstone) -> list[dict[str, Any]]:
        return [
            {
                "index": {
                    "_index": MESSAGES_ALIAS,
                    "_id": t.message_id,
                    "routing": t.community_id,
                    "version": TOMBSTONE_VERSION,
                    "version_type": "external",
                }
            },
            {
                "message_id": t.message_id,
                "community_id": t.community_id,
                "channel_id": t.channel_id,
                "seq": t.seq,
                "status": "deleted",
                "body": "",
            },
        ]

    async def get_messages(self, ids_to_community: dict[str, str]) -> dict[str, dict[str, Any]]:
        """Current sources by id (routing per doc); missing docs are omitted."""
        if not ids_to_community:
            return {}
        docs = [{"_index": MESSAGES_ALIAS, "_id": mid, "routing": cid} for mid, cid in ids_to_community.items()]
        try:
            resp = await self.es.mget(docs=docs)
        except NotFoundError:
            return {}
        return {d["_id"]: d["_source"] for d in resp["docs"] if d.get("found")}

    async def upsert_chunks(self, docs: Sequence[ChunkDoc]) -> None:
        ops: list[dict[str, Any]] = []
        for d in docs:
            ops.append({"index": {"_index": self.chunks_alias, "_id": d.chunk_id, "routing": d.community_id}})
            ops.append(
                {
                    "chunk_id": d.chunk_id,
                    "community_id": d.community_id,
                    "channel_id": d.channel_id,
                    "thread_root_id": d.thread_root_id,
                    "seq_from": d.seq_from,
                    "seq_to": d.seq_to,
                    "message_ids": list(d.message_ids),
                    "anchor_message_id": d.anchor_message_id,
                    "author_ids": list(d.author_ids),
                    "time_from": d.time_from,
                    "time_to": d.time_to,
                    "text": d.text,
                    "embedding": list(d.embedding),
                }
            )
        if ops and not all(await self.bulk(ops)):
            raise RuntimeError("chunk bulk upsert partially failed")

    async def delete_chunks(self, community_id: str, chunk_ids: Sequence[str]) -> None:
        if not chunk_ids:
            return
        ops = [{"delete": {"_index": self.chunks_alias, "_id": cid, "routing": community_id}} for cid in chunk_ids]
        if not all(await self.bulk(ops)):
            raise RuntimeError("chunk bulk delete partially failed")

    async def delete_by(self, index: str, community_id: str, term: dict[str, Any]) -> None:
        filters: list[dict[str, Any]] = [{"term": {"community_id": community_id}}]
        filters += [{"term": {k: v}} for k, v in term.items()]
        try:
            await self.es.delete_by_query(
                index=index,
                routing=community_id,
                conflicts="proceed",
                refresh=True,
                query={"bool": {"filter": filters}},
            )
        except NotFoundError:
            return

    async def tombstone_by(self, community_id: str, term: dict[str, Any]) -> None:
        """Author purge / channel purge on the message index: hard-delete by query.
        Ledger rows are TOMBSTONED first, so late index events are rejected there."""
        await self.delete_by(MESSAGES_ALIAS, community_id, term)

    # ---- reads -----------------------------------------------------------
    @staticmethod
    def _message_filters(f: MessageFilter) -> list[dict[str, Any]]:
        filters: list[dict[str, Any]] = [
            {"term": {"community_id": f.community_id}},
            {"terms": {"channel_id": list(f.channel_ids)}},
            {"term": {"status": "active"}},
        ]
        if f.author_id:
            filters.append({"term": {"author_id": f.author_id}})
        if f.time_from or f.time_to:
            rng: dict[str, str] = {}
            if f.time_from:
                rng["gte"] = f.time_from
            if f.time_to:
                rng["lt"] = f.time_to
            filters.append({"range": {"created_at": rng}})
        if f.has_attachment is not None:
            filters.append({"term": {"has_attachment": f.has_attachment}})
        return filters

    async def search_messages(
        self, q: str, f: MessageFilter, *, size: int, search_after: list[Any] | None = None, highlight: bool = True
    ) -> list[LexicalHit]:
        if not f.channel_ids:
            return []
        body: dict[str, Any] = {
            "query": {
                "bool": {
                    "filter": self._message_filters(f),
                    "must": [
                        {
                            "multi_match": {
                                "query": q,
                                "fields": ["body^2", "body.exact"],
                                "type": "best_fields",
                                "operator": "or",
                                "minimum_should_match": "2<75%",
                            }
                        }
                    ],
                }
            },
            "sort": [{"_score": "desc"}, {"created_at": "desc"}, {"message_id": "asc"}],
            "_source": ["message_id", "channel_id", "seq", "author_id", "created_at", "thread_root_id", "body"],
            "size": size,
            "track_total_hits": False,
        }
        if highlight:
            body["highlight"] = {
                "fields": {"body": {"fragment_size": 160, "number_of_fragments": 1, "no_match_size": 160}},
                "pre_tags": [HL_PRE],
                "post_tags": [HL_POST],
            }
        if search_after:
            body["search_after"] = search_after
        resp = await self.es.search(index=MESSAGES_ALIAS, routing=f.community_id, **body)
        hits: list[LexicalHit] = []
        for h in resp["hits"]["hits"]:
            s = h["_source"]
            hl = (h.get("highlight") or {}).get("body")
            hits.append(
                LexicalHit(
                    message_id=s["message_id"],
                    channel_id=s["channel_id"],
                    seq=int(s["seq"]),
                    author_id=s.get("author_id"),
                    created_at=s.get("created_at", ""),
                    thread_root_id=s.get("thread_root_id"),
                    body=s.get("body") or "",
                    highlight=hl[0] if hl else None,
                    score=float(h.get("_score") or 0.0),
                    sort=list(h.get("sort") or []),
                )
            )
        return hits

    async def knn_chunks(
        self,
        vector: Sequence[float],
        community_id: str,
        channel_ids: Sequence[str],
        *,
        k: int,
        num_candidates: int,
        time_from: str | None = None,
        time_to: str | None = None,
    ) -> list[ChunkHit]:
        if not channel_ids:
            return []
        filters: list[dict[str, Any]] = [
            {"term": {"community_id": community_id}},
            {"terms": {"channel_id": list(channel_ids)}},
        ]
        if time_from or time_to:
            rng: dict[str, str] = {}
            if time_from:
                rng["gte"] = time_from
            if time_to:
                rng["lt"] = time_to
            filters.append({"range": {"time_to": rng}})
        try:
            resp = await self.es.search(
                index=self.chunks_alias,
                routing=community_id,
                size=k,
                knn={
                    "field": "embedding",
                    "query_vector": list(vector),
                    "k": k,
                    "num_candidates": num_candidates,
                    "filter": {"bool": {"filter": filters}},
                },
                source_excludes=["embedding"],
            )
        except NotFoundError:
            return []
        return [self._chunk_hit(h) for h in resp["hits"]["hits"]]

    async def chunks_for_messages(self, community_id: str, message_ids: Sequence[str]) -> dict[str, ChunkHit]:
        """message_id → the chunk containing it (lexical hits mapped onto windows)."""
        if not message_ids:
            return {}
        try:
            resp = await self.es.search(
                index=self.chunks_alias,
                routing=community_id,
                size=len(message_ids),
                query={
                    "bool": {
                        "filter": [
                            {"term": {"community_id": community_id}},
                            {"terms": {"message_ids": list(message_ids)}},
                        ]
                    }
                },
                source_excludes=["embedding"],
            )
        except NotFoundError:
            return {}
        wanted = set(message_ids)
        out: dict[str, ChunkHit] = {}
        for h in resp["hits"]["hits"]:
            hit = self._chunk_hit(h)
            for mid in hit.message_ids:
                if mid in wanted and mid not in out:
                    out[mid] = hit
        return out

    @staticmethod
    def _chunk_hit(h: dict[str, Any]) -> ChunkHit:
        s = h["_source"]
        return ChunkHit(
            chunk_id=s["chunk_id"],
            channel_id=s["channel_id"],
            thread_root_id=s.get("thread_root_id"),
            message_ids=list(s.get("message_ids") or []),
            anchor_message_id=s.get("anchor_message_id", ""),
            seq_from=int(s["seq_from"]),
            seq_to=int(s["seq_to"]),
            time_from=s.get("time_from", ""),
            text=s.get("text", ""),
            score=float(h.get("_score") or 0.0),
        )
