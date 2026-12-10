"""GL-ADR-067 against real Elasticsearch: the model-named vector field added in
place, kNN inside the channel scope, RRF fusion, deferred vectors filled by
backfill, a purge that takes the vectors with it, and BM25 fallback."""

from __future__ import annotations

from typing import Any, Literal

from elasticsearch import AsyncElasticsearch

from glitch_ai.events.sqs import EventEnvelope, Received
from glitch_ai.providers.errors import ProviderUnavailable
from glitch_ai.providers.fake import FakeEmbedding
from search.adapters.es.index import EsIndex
from search.adapters.es.lens import (
    LENS_ALIAS,
    LENS_INDEX,
    LensChunkDoc,
    LensHit,
    LensIndex,
    MissingVector,
    lens_body,
    lens_vector_field,
)
from search.application.lens_indexer import LensIndexer
from search.application.lens_retrieval import LensRetriever

from .conftest import DIMS, refresh

C = "00000000-0000-7000-8000-00000000c001"
CH, OTHER = "00000000-0000-7000-8000-0000000000c1", "00000000-0000-7000-8000-0000000000c2"
S1, S2 = "00000000-0000-7000-8000-0000000000a1", "00000000-0000-7000-8000-0000000000a2"


def _doc(aid: str, src: str, ch: str, sens: str, text: str) -> LensChunkDoc:
    return LensChunkDoc(aid, 1, 0, src, "ATTACHMENT", C, ch, sens, "p.1", "", None, "spec.pdf", text)


class _Flaky:
    """FakeEmbedding that can be switched off, as an Ollama outage."""

    def __init__(self) -> None:
        self.inner = FakeEmbedding(dimensions=DIMS)
        self.down = False

    async def embed(self, texts: list[str], kind: Literal["query", "document"]) -> list[list[float]]:
        if self.down:
            raise ProviderUnavailable("down")
        return await self.inner.embed(texts, kind)


async def _ask(retriever: LensRetriever, sens: list[str]) -> tuple[list[LensHit], str]:
    return await retriever.retrieve(
        "exponential backoff",
        community_id=C,
        channel_id=CH,
        source_ids=None,
        sensitivities=sens,
        excluded_source_ids=(),
        k=5,
    )


async def _lens(index: EsIndex, es: AsyncElasticsearch) -> LensIndex:
    assert await index.ensure_index(LENS_INDEX, LENS_ALIAS, lens_body(1, await index.has_icu()))
    lens = LensIndex(es, vector_field=lens_vector_field("fake-embed", DIMS), dims=DIMS)
    assert await lens.ensure_vector_field()
    assert not await lens.ensure_vector_field()  # idempotent
    return lens


async def test_hybrid_scope_fusion_and_purge(index: EsIndex, es: AsyncElasticsearch) -> None:
    lens = await _lens(index, es)
    emb = FakeEmbedding(dimensions=DIMS)
    chunks = [
        _doc("a1", S1, CH, "PRIVATE", "webhook retry with exponential backoff"),
        _doc("a2", S2, CH, "PUBLIC", "signature verification uses HMAC"),
        _doc("a3", S1, OTHER, "PUBLIC", "webhook retry with exponential backoff"),
    ]
    await lens.upsert(chunks, await emb.embed([d.text for d in chunks], "document"))
    await refresh(es)

    async def embed_query(q: str) -> list[float] | None:
        return (await emb.embed([q], "query"))[0]

    retriever = LensRetriever(lens, embed_query)
    hits, mode = await _ask(retriever, ["PUBLIC", "PRIVATE"])
    assert mode == "hybrid"
    assert hits[0].artifact_id == "a1"
    assert {h.artifact_id for h in hits} <= {"a1", "a2"}  # kNN never leaves the channel
    raw = await es.search(index=LENS_ALIAS, size=1, source_excludes=[lens.vector_field or ""])
    assert lens.vector_field not in raw["hits"]["hits"][0]["_source"]  # hits never carry the vector

    public, _ = await _ask(retriever, ["PUBLIC"])
    assert "a1" not in {h.artifact_id for h in public}  # sensitivity applies to the vector leg too
    knn_only = await lens.knn(
        emb.vector("exponential backoff"),
        community_id=C,
        channel_id=CH,
        source_ids=None,
        sensitivities=["PUBLIC", "PRIVATE"],
        excluded_source_ids=[S1],
        k=5,
        num_candidates=20,
    )
    assert {h.artifact_id for h in knn_only} == {"a2"}  # excluded sources are filtered inside the walk

    await lens.delete_by(C, "source_id", [S1])
    await refresh(es)
    gone, _ = await _ask(retriever, ["PUBLIC", "PRIVATE"])
    assert "a1" not in {h.artifact_id for h in gone}  # purge removes the vector with the doc
    assert await lens.count_missing() == 0


async def test_deferred_vectors_backfill_and_fallback(index: EsIndex, es: AsyncElasticsearch) -> None:
    lens = await _lens(index, es)
    flaky = _Flaky()
    flaky.down = True

    class _Chunks:
        async def chunks(self, artifact_id: str, version: int) -> dict[str, Any]:
            return {
                "community_id": C,
                "channel_id": CH,
                "source_id": S1,
                "source": "ATTACHMENT",
                "sensitivity": "PUBLIC",
                "title": "spec.pdf",
                "chunks": [{"ordinal": 0, "text": "webhook retry with exponential backoff", "anchor": "p.1"}],
            }

    indexer = LensIndexer(lens, _Chunks(), flaky)
    env = EventEnvelope(
        event_id="e1",
        event_type="lens.artifact.ready",
        community_id=C,
        occurred_at="2026-12-10T00:00:00Z",
        payload={"artifact_id": "b1", "artifact_version": 1, "community_id": C, "channel_id": CH},
    )
    msg = Received(message_id="m1", receipt="r1", envelope=env)
    assert await indexer.handle([msg]) == {"m1"}  # embedder down: indexed for BM25, never blocked
    await refresh(es)
    assert await lens.count_missing() == 1

    async def embed_query(q: str) -> list[float] | None:
        return (await flaky.embed([q], "query"))[0]

    retriever = LensRetriever(lens, embed_query)
    hits, mode = await _ask(retriever, ["PUBLIC"])
    assert mode == "lexical_fallback"
    assert [h.artifact_id for h in hits] == ["b1"]

    assert await indexer.backfill() == 0  # still down: nothing written
    flaky.down = False
    assert await indexer.backfill() == 1
    await refresh(es)
    assert await lens.count_missing() == 0
    hits, mode = await _ask(retriever, ["PUBLIC"])
    assert (mode, [h.artifact_id for h in hits]) == ("hybrid", ["b1"])

    # A doc purged between the missing-vector query and the update is skipped, not recreated.
    await lens.delete_by(C, "artifact_id", ["b1"])
    await refresh(es)
    assert await lens.set_vectors([(MissingVector("b1:0", C, "x"), flaky.inner.vector("x"))]) == 0
    await refresh(es)
    assert (await es.count(index=LENS_ALIAS))["count"] == 0
