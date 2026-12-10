"""Lens (AI-9) in Search: the lens.* consumer and the retrieve extension."""

from __future__ import annotations

from collections.abc import Iterator, Sequence
from types import SimpleNamespace
from typing import Any

import fakeredis.aioredis
import pytest
from fastapi.testclient import TestClient

from glitch_ai.events.sqs import EventEnvelope, Received
from search.adapters.es.lens import LensChunkDoc, LensHit
from search.adapters.http.app import create_app
from search.application.acl import Acl
from search.application.lens_indexer import LensIndexer, Stale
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
    def __init__(self) -> None:
        self.docs: dict[str, LensChunkDoc] = {}
        self.deleted: list[tuple[str, str, list[str]]] = []
        self.searches: list[dict[str, Any]] = []

    async def upsert(self, docs: Sequence[LensChunkDoc]) -> None:
        for d in docs:
            self.docs[f"{d.artifact_id}:{d.ordinal}"] = d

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
