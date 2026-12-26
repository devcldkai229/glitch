"""Indexer, lexical search, chunker and store against real Postgres + Elasticsearch."""

from __future__ import annotations

import json
import uuid
from dataclasses import replace
from typing import Any

from elasticsearch import AsyncElasticsearch

from glitch_ai.clients.community import ChannelDirectory
from glitch_ai.events.sqs import Received, parse_envelope
from glitch_ai.providers.fake import FakeEmbedding
from glitch_ai.providers.registry import ProviderRegistry, RegistryConfig
from search.adapters.es.index import MESSAGES_ALIAS, EsIndex, MessageFilter, chunks_index_name
from search.adapters.postgres.store import DirtyMark, SearchStore
from search.application.chunker import Chunker
from search.application.indexer import Indexer

from ..unit.fakes import FakeMessages
from .conftest import DIMS, refresh

COMMUNITY = str(uuid.uuid4())
CH = str(uuid.uuid4())
OTHER = str(uuid.uuid4())
AUTHOR = str(uuid.uuid4())


class Directory:
    def __init__(self, ai: bool = True) -> None:
        self.ai = ai

    async def list_channels(self, community_id: str) -> ChannelDirectory:
        return ChannelDirectory(
            community_state="ACTIVE",
            channels=((CH, "ACTIVE"), (OTHER, "ACTIVE")),
            ai_enabled=self.ai,
            ai_disabled_channel_ids=frozenset(),
        )

    async def readable_channels(self, *a: Any, **k: Any) -> Any:
        raise NotImplementedError

    async def allowed_channels(self, *a: Any, **k: Any) -> set[str]:
        raise NotImplementedError


def ev(
    event_type: str, payload: dict[str, Any], *, event_id: str | None = None, occurred_at: str = "2026-11-20T09:00:00Z"
) -> Received:
    env = parse_envelope(
        json.dumps(
            {
                "event_id": event_id or str(uuid.uuid4()),
                "event_type": event_type,
                "schema_version": 1,
                "community_id": payload.get("community_id"),
                "channel_id": payload.get("channel_id"),
                "occurred_at": occurred_at,
                "payload": payload,
            }
        )
    )
    assert env is not None
    return Received(message_id=str(uuid.uuid4()), receipt="r", envelope=env)


def created(mid: str, seq: int, body: str, channel: str = CH) -> Received:
    return ev(
        "message.created",
        {
            "id": mid,
            "channel_id": channel,
            "community_id": COMMUNITY,
            "author_id": AUTHOR,
            "body": body,
            "seq": seq,
            "attachment_ids": [],
        },
    )


def edited(mid: str, seq: int, rev: int, body: str | None) -> Received:
    return ev(
        "message.edited",
        {
            "id": mid,
            "channel_id": CH,
            "community_id": COMMUNITY,
            "author_id": AUTHOR,
            "seq": seq,
            "content_revision": rev,
            "body": body,
        },
        occurred_at="2026-11-21T10:00:00Z",
    )


def deleted(mid: str, seq: int) -> Received:
    return ev("message.deleted", {"id": mid, "channel_id": CH, "community_id": COMMUNITY, "seq": seq, "deleted": True})


async def source(es: AsyncElasticsearch, mid: str) -> dict[str, Any]:
    r = await es.get(index=MESSAGES_ALIAS, id=mid, routing=COMMUNITY)
    return dict(r["_source"])


async def search(index: EsIndex, q: str, channels: list[str]) -> list[str]:
    hits = await index.search_messages(q, MessageFilter(community_id=COMMUNITY, channel_ids=channels), size=20)
    return [h.message_id for h in hits]


async def test_out_of_order_events_never_resurrect_deleted(
    store: SearchStore, index: EsIndex, es: AsyncElasticsearch
) -> None:
    ix = Indexer(store, index, Directory())
    mid = str(uuid.uuid4())
    # F-018: delete arrives, then a stale edit (rev 3), then the original create.
    batch = [deleted(mid, 1), edited(mid, 1, 3, "hồi sinh"), created(mid, 1, "ban đầu")]
    for r in batch:
        assert r.message_id in await ix.handle([r])
    await refresh(es)
    doc = await source(es, mid)
    assert doc["status"] == "deleted" and doc["body"] == ""
    assert await search(index, "hồi sinh", [CH]) == []


async def test_edit_before_create_keeps_newest_and_dedupes(
    store: SearchStore, index: EsIndex, es: AsyncElasticsearch
) -> None:
    ix = Indexer(store, index, Directory())
    mid = str(uuid.uuid4())
    e = edited(mid, 2, 2, "bản sửa mới")
    assert e.message_id in await ix.handle([e, created(mid, 2, "bản gốc")])
    await refresh(es)
    assert (await source(es, mid))["body"] == "bản sửa mới"
    # Redelivery of the same event id is acknowledged without a second write.
    again = Received(message_id="again", receipt="r", envelope=e.envelope)
    assert await ix.handle([again]) == {"again"}


async def test_moderation_hidden_then_visible_edit(store: SearchStore, index: EsIndex, es: AsyncElasticsearch) -> None:
    ix = Indexer(store, index, Directory())
    mid = str(uuid.uuid4())
    await ix.handle([created(mid, 3, "nội dung")])
    await ix.handle([edited(mid, 3, 2, None)])
    await refresh(es)
    assert (await source(es, mid))["status"] == "hidden"
    await ix.handle([edited(mid, 3, 3, "nội dung đã sửa")])
    await refresh(es)
    assert (await source(es, mid))["status"] == "active"


async def test_message_shown_again_returns_to_the_index(
    store: SearchStore, index: EsIndex, es: AsyncElasticsearch
) -> None:
    """Edited while hidden, then a moderator dismisses the finding: same revision, text back."""
    ix = Indexer(store, index, Directory(ai=False))
    messages = FakeMessages()
    mid = str(uuid.uuid4())
    await ix.handle([created(mid, 3, "nội dung")])
    await ix.handle([edited(mid, 3, 2, None)])
    messages.add(mid, CH, 3, "nội dung đã sửa")
    messages.rows[mid] = replace(messages.rows[mid], author_id=AUTHOR, content_revision=2)
    ids = {"id": mid, "channel_id": CH, "community_id": COMMUNITY, "seq": 3}
    await ix.handle([ev("message.moderated", {**ids, "moderation_state": "VISIBLE"})])
    chunker = Chunker(
        store=store,
        index=index,
        messages=messages,
        community=Directory(ai=False),
        embedder=None,
        index_name=chunks_index_name("fake-embed", DIMS),
        debounce_s=0,
    )
    assert (await chunker.run_once(debounce_s=0)).lexical == 1
    await refresh(es)
    doc = await source(es, mid)
    assert (doc["status"], doc["body"]) == ("active", "nội dung đã sửa")


async def test_vietnamese_folding_and_acl_filter(store: SearchStore, index: EsIndex, es: AsyncElasticsearch) -> None:
    ix = Indexer(store, index, Directory())
    a, b = str(uuid.uuid4()), str(uuid.uuid4())
    await ix.handle([created(a, 10, "Hạn chót nộp đồ án là thứ Sáu"), created(b, 1, "Hạn chót bí mật", OTHER)])
    await refresh(es)
    assert await search(index, "han chot do an", [CH]) == [a]
    assert await search(index, "hạn chót", [CH]) == [a]  # OTHER not in the caller's channels
    assert set(await search(index, "hạn chót", [CH, OTHER])) == {a, b}


async def test_author_purge_and_channel_delete(store: SearchStore, index: EsIndex, es: AsyncElasticsearch) -> None:
    ix = Indexer(store, index, Directory())
    mid = str(uuid.uuid4())
    await ix.handle([created(mid, 20, "sẽ bị xoá")])
    await ix.handle(
        [ev("message.author_purged", {"channel_id": CH, "community_id": COMMUNITY, "author_id": AUTHOR, "count": 1})]
    )
    late = edited(mid, 20, 5, "quay lại")
    await ix.handle([late])
    await refresh(es)
    assert await search(index, "xoá quay lại", [CH]) == []
    await ix.handle([ev("channel.deleted", {"channel_id": CH, "community_id": COMMUNITY, "slug": "x"})])


def _registry() -> ProviderRegistry:
    return ProviderRegistry(
        RegistryConfig.from_mapping({"embeddings": {"messages": {"model": "fake:fake-embed", "dimensions": DIMS}}}),
        allow_paid=False,
    )


async def test_chunker_builds_windows_and_skips_unchanged(
    store: SearchStore, index: EsIndex, es: AsyncElasticsearch
) -> None:
    msgs = FakeMessages()
    for i in range(1, 8):
        msgs.add(f"00000000-0000-7000-8000-{i:012d}", CH, i, f"thảo luận deploy docker lần {i}", minute=i)
    registry = _registry()
    emb = registry.embedder("messages")
    fake = registry.fake("fake:fake-embed")
    assert isinstance(fake, FakeEmbedding)
    name = chunks_index_name("fake-embed", DIMS)
    chunker = Chunker(
        store=store,
        index=index,
        messages=msgs,
        community=Directory(),  # type: ignore[arg-type]
        embedder=emb,
        index_name=name,
        debounce_s=0,
    )

    await store.mark_dirty([DirtyMark(CH, COMMUNITY, 0)])
    s1 = await chunker.run_once(debounce_s=0)
    assert s1.embedded == 1 and fake.calls == 1
    await refresh(es)
    hits = await index.knn_chunks(fake.vector("deploy docker"), COMMUNITY, [CH], k=5, num_candidates=20)
    assert hits and hits[0].message_ids[0].endswith("000000000001")

    # Same content re-marked: hash matches, no embedding call.
    await store.mark_dirty([DirtyMark(CH, COMMUNITY, 3)])
    s2 = await chunker.run_once(debounce_s=0)
    assert s2.embedded == 0 and s2.kept == 1 and fake.calls == 1

    # A delete inside the window rebuilds it without that line.
    msgs.add("00000000-0000-7000-8000-000000000004", CH, 4, "", deleted=True, minute=4)
    await store.mark_dirty([DirtyMark(CH, COMMUNITY, 4)])
    s3 = await chunker.run_once(debounce_s=0)
    assert s3.embedded == 1
    await refresh(es)
    hits = await index.knn_chunks(fake.vector("deploy docker"), COMMUNITY, [CH], k=5, num_candidates=20)
    assert all(not m.endswith("000000000004") for h in hits for m in h.message_ids)


async def test_chunker_respects_consent(store: SearchStore, index: EsIndex) -> None:
    msgs = FakeMessages()
    msgs.add("00000000-0000-7000-8000-000000000099", CH, 1, "nội dung", minute=1)
    registry = _registry()
    chunker = Chunker(
        store=store,
        index=index,
        messages=msgs,
        community=Directory(ai=False),  # type: ignore[arg-type]
        embedder=registry.embedder("messages"),
        index_name=chunks_index_name("fake-embed", DIMS),
        debounce_s=0,
    )
    await store.mark_dirty([DirtyMark(CH, COMMUNITY, 0)])
    stats = await chunker.run_once(debounce_s=0)
    assert stats.embedded == 0
    assert await store.claim_dirty(limit=5, debounce_s=0) == []  # dropped, not retried


async def test_dirty_claim_lease_and_remark(store: SearchStore) -> None:
    await store.mark_dirty([DirtyMark(CH, COMMUNITY, 50)])
    claims = await store.claim_dirty(limit=5, debounce_s=0)
    assert len(claims) == 1 and await store.claim_dirty(limit=5, debounce_s=0) == []  # leased
    await store.mark_dirty([DirtyMark(CH, COMMUNITY, 10)])  # changed while working
    await store.finish_dirty(claims[0])
    again = await store.claim_dirty(limit=5, debounce_s=0)
    assert len(again) == 1 and again[0].min_seq == 10
    await store.finish_dirty(again[0])
    assert await store.claim_dirty(limit=5, debounce_s=0) == []
