"""Full backfill (DRIFT-24) against real Postgres + Elasticsearch."""

from __future__ import annotations

import uuid

import pytest
from elasticsearch import AsyncElasticsearch

from glitch_ai.clients.community import ChannelDirectory
from glitch_ai.clients.errors import AuthorityUnavailable
from glitch_ai.clients.messaging import RangePage
from search.adapters.es.index import ChunkDoc, EsIndex, MessageFilter, chunks_body, chunks_index_name
from search.adapters.postgres.backfill import BackfillStore
from search.adapters.postgres.store import DirtyMark, SearchStore
from search.application import backfill as mod
from search.application.backfill import Backfill, DiskLow

from ..unit.fakes import FakeMessages
from .conftest import DIMS, refresh

COMMUNITIES = sorted(str(uuid.uuid4()) for _ in range(3))  # AI on, AI off, being deleted
CHANNELS = {c: [str(uuid.uuid4()) for _ in range(2)] for c in COMMUNITIES}


class Directory:
    async def list_communities(self, after_id: str = "", limit: int = 1000) -> list[str]:
        return [c for c in COMMUNITIES if c > after_id][:limit]

    async def list_channels(self, community_id: str) -> ChannelDirectory:
        n = COMMUNITIES.index(community_id)
        return ChannelDirectory(
            community_state="DELETING" if n == 2 else "ACTIVE",
            channels=tuple((c, "ACTIVE") for c in CHANNELS[community_id]),
            ai_enabled=n == 0,
            ai_disabled_channel_ids=frozenset(CHANNELS[community_id][1:]),
        )


class Messages(FakeMessages):
    fail_after: int | None = None  # calls before Messaging "goes down"

    async def range(self, *a: object, **k: object) -> RangePage:
        if self.fail_after is not None:
            if self.fail_after <= 0:
                raise AuthorityUnavailable("down")
            self.fail_after -= 1
        return await super().range(*a, **k)  # type: ignore[arg-type]


@pytest.fixture
def messages() -> Messages:
    m = Messages()
    author = str(uuid.uuid4())
    for c in COMMUNITIES:
        for ch in CHANNELS[c]:
            for seq in range(1, 13):
                mid = str(uuid.uuid4())
                row = m.add(mid, ch, seq, f"tin nhắn số {seq}", deleted=seq == 3, moderation="VISIBLE")
                m.rows[mid] = type(row)(**{**row.__dict__, "author_id": author})
    return m


def runner(store: SearchStore, index: EsIndex, messages: Messages, **k: object) -> Backfill:
    return Backfill(
        store=BackfillStore(store.pool),
        index=index,
        messages=messages,
        community=Directory(),
        workers=2,
        backoff_s=0,
        **k,  # type: ignore[arg-type]
    )


async def found(index: EsIndex, community: str) -> set[str]:
    f = MessageFilter(community_id=community, channel_ids=CHANNELS[community])
    return {h.message_id for h in await index.search_messages("tin nhắn", f, size=100)}


async def test_everything_visible_is_indexed_once(
    store: SearchStore, index: EsIndex, es: AsyncElasticsearch, messages: Messages, monkeypatch: pytest.MonkeyPatch
) -> None:
    monkeypatch.setattr(mod, "PAGE", 5)
    b = runner(store, index, messages)
    assert await b.plan() == 4  # the community being deleted is left out
    p = await b.lexical()
    await refresh(es)
    assert p.messages == 4 * 11 and p.channels == 4
    visible = {r.id for r in messages.rows.values() if r.visible and r.channel_id in CHANNELS[COMMUNITIES[1]]}
    assert await found(index, COMMUNITIES[1]) == visible
    assert await found(index, COMMUNITIES[2]) == set()
    assert await store.pool.fetchval("SELECT count(*) FROM search.search_projection_ledger") == 44
    # A second run has nothing to do, and planning again keeps the progress.
    assert await b.plan(restart=True) == 4
    assert (await b.lexical()).messages == 0


async def test_stops_when_messaging_is_down_and_continues_without_gaps(
    store: SearchStore, index: EsIndex, es: AsyncElasticsearch, messages: Messages, monkeypatch: pytest.MonkeyPatch
) -> None:
    monkeypatch.setattr(mod, "PAGE", 5)
    b = runner(store, index, messages)
    await b.plan()
    messages.fail_after = 3
    with pytest.raises(AuthorityUnavailable):
        await b.lexical()
    before = (await b.store.status()).messages
    assert 0 < before < 44

    messages.fail_after = None
    again = runner(store, index, messages)
    p = await again.lexical()
    await refresh(es)
    assert before + p.messages == 44
    assert len(await found(index, COMMUNITIES[0])) == 22


async def test_erased_and_newer_messages_stay_as_they_are(
    store: SearchStore, index: EsIndex, es: AsyncElasticsearch, messages: Messages
) -> None:
    ch = CHANNELS[COMMUNITIES[0]][0]
    rows = [r for r in messages.rows.values() if r.channel_id == ch and r.visible]
    await store.pool.executemany(
        """INSERT INTO search.search_projection_ledger
           (message_id, community_id, channel_id, author_id, seq, content_revision, status, last_event_id)
           VALUES ($1, $2, $3, NULL, 1, $4, $5, gen_random_uuid())""",
        [
            (uuid.UUID(rows[0].id), uuid.UUID(COMMUNITIES[0]), uuid.UUID(ch), 1, "TOMBSTONED"),
            (uuid.UUID(rows[1].id), uuid.UUID(COMMUNITIES[0]), uuid.UUID(ch), 7, "ACTIVE"),
        ],
    )
    b = runner(store, index, messages)
    await b.plan()
    await b.lexical()
    await refresh(es)
    assert rows[0].id not in await found(index, COMMUNITIES[0])
    ledger = await store.ledger([rows[0].id, rows[1].id])
    assert ledger[rows[0].id].status == "TOMBSTONED"
    assert ledger[rows[1].id].content_revision == 7


async def test_low_disk_stops_before_writing(store: SearchStore, index: EsIndex, messages: Messages) -> None:
    b = runner(store, index, messages, free_bytes=lambda: 1, min_free_bytes=2)
    await b.plan()
    with pytest.raises(DiskLow):
        await b.lexical()
    status = await b.store.status()
    assert status.messages == 0 and status.lexical_done == 0
    # Nothing stays leased: the next run starts at once.
    assert len(await b.store.claim(10)) == 4


async def test_semantic_feeds_only_ai_channels_and_leaves_room(
    store: SearchStore, index: EsIndex, messages: Messages
) -> None:
    b = runner(store, index, messages)
    await b.plan()
    assert await b.store.feed_semantic(64) == 0  # not indexed yet
    await b.lexical()
    await store.mark_dirty([DirtyMark(str(uuid.uuid4()), COMMUNITIES[1], 0, False)])
    assert await b.store.feed_semantic(1) == 0  # the queue is full with a new message
    assert await b.store.feed_semantic(2, debounce_s=120) == 1
    # History does not wait for the debounce; the new message still does.
    due = await store.claim_dirty(limit=8, debounce_s=119)
    assert [c.channel_id for c in due] == [CHANNELS[COMMUNITIES[0]][0]]
    queued = await store.pool.fetch("SELECT channel_id FROM search.chunk_dirty_channels")
    assert CHANNELS[COMMUNITIES[0]][0] in {str(r["channel_id"]) for r in queued}
    assert CHANNELS[COMMUNITIES[0]][1] not in {str(r["channel_id"]) for r in queued}  # AI off in this channel
    assert (await b.store.status()).semantic_todo == 0


async def test_compacting_the_chunk_index_keeps_every_window_searchable(es: AsyncElasticsearch, index: EsIndex) -> None:
    body = chunks_body(1, await index.has_icu(), DIMS)
    old = chunks_index_name("fake-embed", DIMS)
    await es.indices.delete(index=old)
    legacy = {k: v for k, v in body["mappings"].items() if k != "_source"}
    await es.indices.create(
        index=old,
        settings=body["settings"],
        mappings=legacy,
        aliases={"glitch-chunks": {"is_write_index": True}},
    )
    vector = [1.0] + [0.0] * (DIMS - 1)

    def doc(n: int) -> ChunkDoc:
        return ChunkDoc(
            chunk_id=str(uuid.uuid4()),
            community_id=COMMUNITIES[0],
            channel_id=CHANNELS[COMMUNITIES[0]][0],
            thread_root_id=None,
            seq_from=n,
            seq_to=n,
            message_ids=[str(uuid.uuid4())],
            anchor_message_id=str(uuid.uuid4()),
            author_ids=[],
            time_from="2026-01-01T00:00:00Z",
            time_to="2026-01-01T00:00:00Z",
            text="window",
            embedding=vector,
        )

    await index.upsert_chunks([doc(1), doc(2)])
    moved = await index.compact_chunks(body, poll_s=0.1)
    assert moved == {"index": f"{old}-compact", "moved": 2}
    assert not await es.indices.exists(index=old)
    await index.upsert_chunks([doc(3)])  # writes go on, through the same alias
    await refresh(es)
    hits = await es.search(
        index="glitch-chunks", knn={"field": "embedding", "query_vector": vector, "k": 5, "num_candidates": 10}
    )
    assert len(hits["hits"]["hits"]) == 3
    assert all("embedding" not in h["_source"] for h in hits["hits"]["hits"])
    # A second run and es-init change nothing.
    assert (await index.compact_chunks(body))["moved"] == 0
    assert await index.ensure_index(old, "glitch-chunks", body) is False
