"""Lens (AI-9) in Search: the lens.* consumer and the retrieve extension."""

from __future__ import annotations

from collections.abc import Iterator, Sequence
from types import SimpleNamespace
from typing import Any

import fakeredis.aioredis
import pytest
from fastapi.testclient import TestClient

from glitch_ai.events.sqs import EventEnvelope, Received
from glitch_ai.providers.errors import ProviderUnavailable
from glitch_ai.providers.fake import FakeEmbedding
from search.adapters.es.lens import DELETE_ATTEMPTS, LensChunkDoc, LensHit, LensIndex, MissingVector
from search.adapters.http.app import create_app
from search.application.acl import Acl
from search.application.lens_indexer import LensIndexer, Stale
from search.application.lens_retrieval import LensRetriever, fuse
from search.application.retrieval import Retriever

from .fakes import FakeCommunity, FakeIndex, FakeMessages

KEY = "k" * 40
C = "00000000-0000-7000-8000-00000000c001"
CH = "00000000-0000-7000-8000-0000000000c1"
OTHER = "00000000-0000-7000-8000-0000000000c2"
SRC = "00000000-0000-7000-8000-0000000000a5"
ALICE = "00000000-0000-7000-8000-0000000000a1"
BOB = "00000000-0000-7000-8000-0000000000b2"


class FakeLensIndex:
    def __init__(self, vector_field: str | None = None) -> None:
        self.vector_field = vector_field
        self.docs: dict[str, LensChunkDoc] = {}
        self.vectors: dict[str, list[float]] = {}
        self.deleted: list[tuple[str, str, list[str]]] = []
        self.searches: list[dict[str, Any]] = []
        self.knn_fail = False

    async def upsert(self, docs: Sequence[LensChunkDoc], vectors: Sequence[Sequence[float]] | None = None) -> None:
        for i, d in enumerate(docs):
            self.docs[f"{d.artifact_id}:{d.ordinal}"] = d
            if vectors is not None:
                self.vectors[f"{d.artifact_id}:{d.ordinal}"] = list(vectors[i])

    async def missing_vectors(self, size: int) -> list[MissingVector]:
        return [MissingVector(k, d.community_id, d.text) for k, d in self.docs.items() if k not in self.vectors][:size]

    async def set_vectors(self, items: Sequence[tuple[MissingVector, Sequence[float]]]) -> int:
        done = 0
        for m, v in items:
            if m.doc_id in self.docs:
                self.vectors[m.doc_id] = list(v)
                done += 1
        return done

    async def knn(self, vector: Sequence[float], **kw: Any) -> list[LensHit]:
        if self.knn_fail:
            raise RuntimeError("knn down")
        hits = await self.search("", **kw)
        # Reverse order with only vectored docs: fusion must merge two different rankings.
        return [h for h in reversed(hits) if h.doc_id in self.vectors]

    async def delete_by(self, community_id: str, field: str, values: Sequence[str]) -> None:
        self.deleted.append((community_id, field, list(values)))
        self.docs = {k: d for k, d in self.docs.items() if getattr(d, field) not in values}

    async def search(self, q: str, **kw: Any) -> list[LensHit]:
        self.searches.append(kw)
        return [
            LensHit(
                d.artifact_id,
                d.artifact_version,
                d.source_id,
                d.source,
                d.channel_id,
                d.sensitivity,
                d.anchor,
                d.path,
                d.commit,
                d.title,
                d.text,
                1.0,
                d.ordinal,
            )
            for d in self.docs.values()
            if d.channel_id == kw["channel_id"]
            and (kw["source_ids"] is None or d.source_id in kw["source_ids"])
            and d.source_id not in kw.get("excluded_source_ids", ())
            and d.sensitivity in kw["sensitivities"]
        ]


class FakeLens:
    def __init__(self) -> None:
        self.stale: set[str] = set()
        self.fail = False

    async def chunks(self, artifact_id: str, version: int) -> dict[str, Any]:
        if self.fail:
            raise RuntimeError("lens down")
        if artifact_id in self.stale:
            raise Stale()
        return {
            "artifact_id": artifact_id,
            "artifact_version": version,
            "channel_id": CH,
            "community_id": C,
            "source": "ATTACHMENT",
            "source_id": SRC,
            "title": "spec.pdf",
            "path": "",
            "commit": None,
            "sensitivity": "PRIVATE",
            "chunks": [
                {"ordinal": 0, "anchor": "p.1", "text": "retry with backoff"},
                {"ordinal": 1, "anchor": "p.2", "text": "signature check"},
            ],
        }


def _event(event_type: str, payload: dict[str, Any], mid: str = "m1") -> Received:
    env = EventEnvelope(
        event_id=mid,
        event_type=event_type,
        community_id=C,
        channel_id=CH,
        occurred_at="2026-12-07T00:00:00Z",
        payload=payload,
    )
    return Received(message_id=mid, receipt="r", envelope=env)


def _ready(aid: str, supersedes: list[str] | None = None, mid: str = "m1") -> Received:
    return _event(
        "lens.artifact.ready",
        {
            "artifact_id": aid,
            "channel_id": CH,
            "community_id": C,
            "source": "ATTACHMENT",
            "source_id": SRC,
            "artifact_version": 1,
            "supersedes": supersedes or [],
            "sensitivity": "PRIVATE",
            "chunks": 2,
        },
        mid,
    )


async def test_ready_indexes_chunks_fetched_from_lens_and_drops_superseded() -> None:
    idx, lens = FakeLensIndex(), FakeLens()
    li = LensIndexer(idx, lens)  # type: ignore[arg-type]
    assert await li.handle([_ready("a1")]) == {"m1"}
    assert sorted(idx.docs) == ["a1:0", "a1:1"]
    assert idx.docs["a1:0"].sensitivity == "PRIVATE"
    assert await li.handle([_ready("a2", ["a1"], "m2")]) == {"m2"}
    assert sorted(idx.docs) == ["a2:0", "a2:1"]


async def test_stale_event_is_acked_and_indexes_nothing() -> None:
    idx, lens = FakeLensIndex(), FakeLens()
    lens.stale.add("old")
    assert await LensIndexer(idx, lens).handle([_ready("old")]) == {"m1"}  # type: ignore[arg-type]
    assert idx.docs == {}


async def test_lens_down_leaves_the_message_for_redelivery() -> None:
    idx, lens = FakeLensIndex(), FakeLens()
    lens.fail = True
    assert await LensIndexer(idx, lens).handle([_ready("a1")]) == set()  # type: ignore[arg-type]


async def test_source_removed_deletes_by_source() -> None:
    idx, lens = FakeLensIndex(), FakeLens()
    li = LensIndexer(idx, lens)  # type: ignore[arg-type]
    await li.handle([_ready("a1")])
    removed = _event("lens.source.removed", {"source_id": SRC, "channel_id": CH, "reason": "UNBOUND"}, "m2")
    assert await li.handle([removed]) == {"m2"}
    assert idx.docs == {}
    assert idx.deleted[-1] == (C, "source_id", [SRC])


async def test_artifact_deleted_drops_those_artifacts_only() -> None:
    idx, lens = FakeLensIndex(), FakeLens()
    li = LensIndexer(idx, lens)  # type: ignore[arg-type]
    await li.handle([_ready("a1"), _ready("a2", mid="m2")])
    deleted = _event("lens.artifact.deleted", {"source_id": SRC, "channel_id": CH, "artifact_ids": ["a1"]}, "m3")
    assert await li.handle([deleted]) == {"m3"}
    assert sorted(idx.docs) == ["a2:0", "a2:1"]


async def test_mismatched_scope_is_never_indexed() -> None:
    idx, lens = FakeLensIndex(), FakeLens()
    ev = _ready("a1")
    ev.envelope.payload["channel_id"] = OTHER  # the event names another channel than Lens returns
    assert await LensIndexer(idx, lens).handle([ev]) == {"m1"}  # type: ignore[arg-type]
    assert idx.docs == {}


@pytest.fixture
def env() -> Iterator[SimpleNamespace]:
    redis = fakeredis.aioredis.FakeRedis(decode_responses=True)
    community = FakeCommunity(readable={ALICE: {CH}, BOB: set()})
    messages = FakeMessages()
    acl = Acl(community, redis)
    lens_index = FakeLensIndex()
    lens_index.docs["a1:0"] = LensChunkDoc(
        "a1", 1, 0, SRC, "ATTACHMENT", C, CH, "PRIVATE", "p.4", "", None, "spec.pdf", "retry with backoff"
    )

    async def noop() -> None:
        return None

    container = SimpleNamespace(
        settings=SimpleNamespace(internal_key=KEY),
        acl=acl,
        retriever=Retriever(FakeIndex(messages), acl, messages, redis, None),  # type: ignore[arg-type]
        lens_index=lens_index,
        lens_retriever=LensRetriever(lens_index, None),  # type: ignore[arg-type]
        aclose=noop,
    )

    async def build() -> Any:
        return container

    with TestClient(create_app(build)) as client:
        yield SimpleNamespace(client=client, community=community, lens_index=lens_index)


def _retrieve(env: SimpleNamespace, user: str, lens: dict[str, Any] | None) -> Any:
    body: dict[str, Any] = {"user_id": user, "community_id": C, "query": "retry", "mode": "lexical"}
    if lens is not None:
        body["lens"] = lens
    r = env.client.post("/internal/v1/retrieve", json=body, headers={"X-Glitch-Internal-Key": KEY})
    assert r.status_code == 200
    return r.json()


def test_retrieve_returns_lens_hits_for_a_readable_channel(env: SimpleNamespace) -> None:
    out = _retrieve(env, ALICE, {"channel_id": CH, "active_source_ids": [SRC], "max_sensitivity": "PRIVATE"})
    [hit] = out["lens_evidence"]
    assert (hit["kind"], hit["anchor"], hit["sensitivity"]) == ("LENS", "p.4", "PRIVATE")


def test_retrieve_lens_acl_sources_and_sensitivity(env: SimpleNamespace) -> None:
    scope = {"channel_id": CH, "active_source_ids": [SRC], "max_sensitivity": "PRIVATE"}
    assert _retrieve(env, BOB, scope)["lens_evidence"] == []  # cannot read the channel
    assert _retrieve(env, ALICE, {**scope, "active_source_ids": []})["lens_evidence"] == []  # nothing served
    assert _retrieve(env, ALICE, {**scope, "max_sensitivity": "PUBLIC"})["lens_evidence"] == []  # private hidden
    assert _retrieve(env, ALICE, None)["lens_evidence"] == []


def test_retrieve_lens_channel_scope_with_exclusions(env: SimpleNamespace) -> None:
    """S2: Lens sends what to skip, not a whitelist that grows with the sources."""
    scope = {"channel_id": CH, "excluded_source_ids": [SRC.upper()], "max_sensitivity": "PRIVATE"}
    _retrieve(env, ALICE, scope)
    kw = env.lens_index.searches[-1]
    assert kw["source_ids"] is None and kw["excluded_source_ids"] == [SRC]
    bad = {**scope, "excluded_source_ids": ["not-a-uuid"]}
    r = env.client.post(
        "/internal/v1/retrieve",
        json={"user_id": ALICE, "community_id": C, "query": "retry", "mode": "lexical", "lens": bad},
        headers={"X-Glitch-Internal-Key": KEY},
    )
    assert r.status_code == 400


def test_retrieve_lens_respects_channel_ai_off(env: SimpleNamespace) -> None:
    env.community.disabled.add(CH)  # set before the first lookup: the ACL view is cached briefly
    scope = {"channel_id": CH, "active_source_ids": [SRC], "max_sensitivity": "PRIVATE"}
    assert _retrieve(env, ALICE, scope)["lens_evidence"] == []


class FlakyEmbedding(FakeEmbedding):
    def __init__(self) -> None:
        super().__init__(dimensions=8)
        self.down = False

    async def embed(self, texts: list[str], kind: Any) -> list[list[float]]:
        if self.down:
            raise ProviderUnavailable("down")
        return await super().embed(texts, kind)


async def test_ready_embeds_chunks_when_the_vector_field_exists() -> None:
    idx, emb = FakeLensIndex("emb_fake_8"), FlakyEmbedding()
    assert await LensIndexer(idx, FakeLens(), emb).handle([_ready("a1")]) == {"m1"}  # type: ignore[arg-type]
    assert set(idx.vectors) == {"a1:0", "a1:1"}


async def test_embedder_down_indexes_bm25_now_and_backfills_later() -> None:
    idx, emb = FakeLensIndex("emb_fake_8"), FlakyEmbedding()
    li = LensIndexer(idx, FakeLens(), emb)  # type: ignore[arg-type]
    emb.down = True
    assert await li.handle([_ready("a1")]) == {"m1"}  # never blocked by the embedder
    assert set(idx.docs) == {"a1:0", "a1:1"} and idx.vectors == {}
    assert await li.backfill() == 0
    emb.down = False
    assert await li.backfill() == 2
    assert await li.backfill() == 0
    assert set(idx.vectors) == {"a1:0", "a1:1"}


async def test_no_vector_field_means_no_embedding() -> None:
    idx, emb = FakeLensIndex(None), FlakyEmbedding()
    li = LensIndexer(idx, FakeLens(), emb)  # type: ignore[arg-type]
    await li.handle([_ready("a1")])
    assert idx.vectors == {} and emb.calls == 0
    assert await li.backfill() == 0


def _hit(aid: str) -> LensHit:
    return LensHit(aid, 1, SRC, "ATTACHMENT", CH, "PUBLIC", "", "", None, "", "", 1.0)


def test_fuse_is_rrf_by_chunk_id() -> None:
    a, b, c = _hit("a"), _hit("b"), _hit("c")
    out = fuse([a, b], [c, b], 3)
    assert [h.artifact_id for h in out] == ["b", "a", "c"]  # b is in both lists
    assert out[0].score > out[1].score


async def _retrieve_modes(idx: FakeLensIndex, embed: Any) -> tuple[list[str], str]:
    hits, mode = await LensRetriever(idx, embed).retrieve(  # type: ignore[arg-type]
        "retry",
        community_id=C,
        channel_id=CH,
        source_ids=None,
        sensitivities=["PUBLIC", "PRIVATE"],
        excluded_source_ids=(),
        k=1,
    )
    return [h.doc_id for h in hits], mode


async def test_retriever_modes_hybrid_lexical_and_fallback() -> None:
    idx, emb = FakeLensIndex("emb_fake_8"), FlakyEmbedding()
    await LensIndexer(idx, FakeLens(), emb).handle([_ready("a1")])  # type: ignore[arg-type]

    async def embed_query(q: str) -> list[float] | None:
        return (await emb.embed([q], "query"))[0]

    async def no_vector(q: str) -> list[float] | None:
        return None

    ids, mode = await _retrieve_modes(idx, embed_query)
    assert mode == "hybrid" and len(ids) == 1  # k bounds the fused list
    assert (await _retrieve_modes(idx, None))[1] == "lexical"
    assert (await _retrieve_modes(idx, no_vector))[1] == "lexical_fallback"
    idx.knn_fail = True
    ids, mode = await _retrieve_modes(idx, embed_query)
    assert mode == "lexical_fallback" and ids == ["a1:0"]  # a kNN error never fails the ask
    assert (await _retrieve_modes(FakeLensIndex(None), embed_query))[1] == "lexical"  # no field: no vector leg


class _DeleteByQueryEs:
    """delete_by_query stub: answers the queued responses in order."""

    def __init__(self, *responses: dict[str, Any]) -> None:
        self.responses = list(responses)
        self.calls = 0

    async def delete_by_query(self, **_: Any) -> dict[str, Any]:
        self.calls += 1
        return self.responses.pop(0)


async def test_purge_retries_docs_the_backfill_touched_after_the_snapshot() -> None:
    es = _DeleteByQueryEs(
        {"deleted": 3, "version_conflicts": 1, "failures": []},
        {"deleted": 1, "version_conflicts": 0},
    )
    await LensIndex(es, alias="lens").delete_by("c1", "source_id", ["s1"])  # type: ignore[arg-type]
    assert es.calls == 2


async def test_purge_raises_instead_of_acking_when_conflicts_or_failures_persist() -> None:
    stuck = _DeleteByQueryEs(*[{"deleted": 0, "version_conflicts": 1}] * DELETE_ATTEMPTS)
    with pytest.raises(RuntimeError, match="version conflicts"):
        await LensIndex(stuck, alias="lens").delete_by("c1", "source_id", ["s1"])  # type: ignore[arg-type]
    assert stuck.calls == DELETE_ATTEMPTS

    broken = _DeleteByQueryEs({"deleted": 0, "failures": [{"shard": 0}]})
    with pytest.raises(RuntimeError, match="shard failures"):
        await LensIndex(broken, alias="lens").delete_by("c1", "source_id", ["s1"])  # type: ignore[arg-type]
