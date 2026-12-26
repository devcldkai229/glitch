"""SQL of the qa schema against real Postgres: idempotency, claims with
SKIP LOCKED, compare-and-set versions, keyset paging, stats; and the card
index filters in Elasticsearch."""

from __future__ import annotations

import asyncio
import math
import uuid
from datetime import UTC, datetime, timedelta

import pytest

from qa.adapters.es.cards import CardIndex
from qa.adapters.postgres.store import NewSuggestion, Store, VersionConflict


def uid() -> str:
    return str(uuid.uuid4())


async def config(store: Store, channel: str, community: str, mode: str = "SUGGEST", start: int = 0) -> None:
    await store.put_config(
        channel_id=channel,
        community_id=community,
        mode=mode,
        min_confidence=0.7,
        public_delay_s=0,
        updated_by=uid(),
        expected_version=None,
        start_seq=start,
    )


async def question(store: Store, channel: str, community: str, *, seq: int = 1, delay: int = 0) -> str:
    mid = uid()
    assert await store.insert_question(
        message_id=mid,
        community_id=community,
        channel_id=channel,
        asker_id=uid(),
        seq=seq,
        mode="SUGGEST",
        score=0.8,
        delay_s=delay,
    )
    return mid


def new_suggestion(q: str, channel: str, community: str) -> NewSuggestion:
    return NewSuggestion(
        id=uid(),
        message_id=q,
        community_id=community,
        channel_id=channel,
        asker_id=uid(),
        mode="SUGGEST",
        answer_md="Đổi port [E1].",
        confidence=0.81,
        evidence=[{"ref": "E1", "message_id": uid(), "channel_id": channel}],
        card_ids=[],
        provider="fake",
        model_id="fake",
        prompt_version="qa.answer@v1",
        input_tokens=10,
        output_tokens=5,
    )


async def test_config_cas_and_cursor_start(store: Store) -> None:
    ch, cm = uid(), uid()
    await config(store, ch, cm, start=40)
    assert (await store.cursors([ch]))[ch] == 40
    with pytest.raises(VersionConflict):
        await config(store, ch, cm)  # second create
    cfg = await store.get_config(ch)
    assert cfg is not None and cfg.version == 1
    upd = await store.put_config(
        channel_id=ch,
        community_id=cm,
        mode="PUBLIC_REPLY",
        min_confidence=0.8,
        public_delay_s=90,
        updated_by=uid(),
        expected_version=1,
        start_seq=10,
    )
    assert upd.version == 2 and upd.mode == "PUBLIC_REPLY"
    assert (await store.cursors([ch]))[ch] == 40  # never moves back
    with pytest.raises(VersionConflict):
        await store.put_config(
            channel_id=ch,
            community_id=cm,
            mode="OFF",
            min_confidence=0.7,
            public_delay_s=0,
            updated_by=uid(),
            expected_version=1,
            start_seq=0,
        )
    assert [c.channel_id for c in await store.active_configs()] == [ch]


async def test_questions_are_idempotent_and_claimed_once(store: Store) -> None:
    ch, cm = uid(), uid()
    mids = [await question(store, ch, cm, seq=i) for i in range(1, 31)]
    q = await store.get_question(mids[0])
    assert q is not None
    assert not await store.insert_question(
        message_id=mids[0],
        community_id=cm,
        channel_id=ch,
        asker_id=q.asker_id,
        seq=1,
        mode="SUGGEST",
        score=0.9,
        delay_s=0,
    )
    later = await question(store, ch, cm, seq=99, delay=3600)
    # Two workers claim concurrently: every due row exactly once, the future one not at all.
    a, b = await asyncio.gather(store.claim_due(limit=20), store.claim_due(limit=20))
    claimed = [x.message_id for x in a + b]
    assert sorted(claimed) == sorted(mids) and later not in claimed
    assert all(x.state == "ANSWERING" and x.attempts == 1 for x in a + b)
    assert await store.claim_due() == []

    s = await store.save_suggestion(new_suggestion(mids[0], ch, cm))
    assert s is not None and s.state == "DELIVERED"
    assert await store.save_suggestion(new_suggestion(mids[0], ch, cm)) is None  # one per question
    q0 = await store.get_question(mids[0])
    assert q0 is not None and q0.state == "SUGGESTED"

    await store.retry_question(mids[1], 0)
    again = await store.claim_due()
    assert [x.message_id for x in again] == [mids[1]] and again[0].attempts == 2
    await store.finish_question(mids[1], "SKIPPED", "no_evidence")
    q1 = await store.get_question(mids[1])
    assert q1 is not None and q1.state == "SKIPPED"


async def test_expired_lease_is_reclaimed(store: Store) -> None:
    ch, cm = uid(), uid()
    mid = await question(store, ch, cm)
    assert len(await store.claim_due(lease_s=0)) == 1
    await asyncio.sleep(0.05)
    again = await store.claim_due()
    assert [x.message_id for x in again] == [mid] and again[0].attempts == 2


async def test_bot_message_is_recorded_once_and_retract_is_terminal(store: Store) -> None:
    ch, cm = uid(), uid()
    mid = await question(store, ch, cm)
    await store.claim_due()
    s = await store.save_suggestion(new_suggestion(mid, ch, cm))
    assert s is not None
    hour_ago = datetime.now(UTC) - timedelta(hours=1)
    assert [x.id for x in await store.private_suggestions(s.asker_id, ch, hour_ago)] == [s.id]
    assert await store.private_suggestions(uid(), ch, hour_ago) == []
    bot = uid()
    p = await store.mark_published(s.id, bot, "PROMOTED")
    assert p is not None and p.bot_message_id == bot
    assert await store.private_suggestions(s.asker_id, ch, hour_ago) == []  # public now
    assert await store.mark_published(s.id, bot, "PROMOTED") is not None  # replay
    assert await store.mark_published(s.id, uid(), "PROMOTED") is None  # a different message never
    r = await store.mark_retracted(s.id)
    assert r is not None and r.state == "RETRACTED"
    assert await store.mark_published(s.id, bot, "PROMOTED") is None
    assert await store.record_feedback(s.id, uid(), "WRONG") == 1
    voter = uid()
    assert await store.record_feedback(s.id, voter, "NOT_HELPFUL") == 2
    assert await store.record_feedback(s.id, voter, "HELPFUL") == 1  # changed their mind


async def test_resolve_queues_curation_once(store: Store) -> None:
    ch, cm = uid(), uid()
    mid, answer = uid(), uid()
    assert await store.resolve(
        message_id=mid, community_id=cm, channel_id=ch, asker_id=uid(), seq=3, answer_ids=[answer]
    )
    assert not await store.resolve(message_id=mid, community_id=cm, channel_id=ch, asker_id=uid(), seq=3, answer_ids=[])
    q = await store.get_question(mid)
    assert q is not None and q.state == "RESOLVED"
    jobs = await store.claim_curation()
    assert [(j.message_id, j.answer_ids) for j in jobs] == [(mid, [answer])]
    assert await store.claim_curation() == []  # leased
    await store.finish_curation(mid, state="DONE", card_id=uid())
    assert await store.claim_curation() == []


async def test_cards_paging_merge_and_invalidation(store: Store) -> None:
    cm, ch, hidden = uid(), uid(), uid()
    ids = []
    for i in range(5):
        c = await store.insert_card(
            card_id=uid(),
            community_id=cm,
            channel_id=ch,
            title=f"Docker port {i}",
            question=f"Câu hỏi {i}",
            answer_md="Map 5433:5432",
            tags=["docker"],
            sources=[uid()],
            status="PUBLISHED",
            confidence=0.9,
            origin="AI",
        )
        ids.append(c.id)
        await asyncio.sleep(0.01)  # distinct updated_at
    await store.insert_card(
        card_id=uid(),
        community_id=cm,
        channel_id=hidden,
        title="Docker secret channel",
        question="?",
        answer_md="x",
        tags=[],
        sources=[uid()],
        status="PUBLISHED",
        confidence=0.9,
        origin="AI",
    )
    page1 = await store.list_cards(cm, channel_ids=[ch], statuses=["PUBLISHED"], query=None, before=None, limit=3)
    assert [c.id for c in page1] == list(reversed(ids))[:3]
    last = page1[-1]
    page2 = await store.list_cards(
        cm, channel_ids=[ch], statuses=["PUBLISHED"], query=None, before=(last.updated_at, last.id), limit=3
    )
    assert [c.id for c in page2] == list(reversed(ids))[3:]
    found = await store.list_cards(cm, channel_ids=[ch], statuses=["PUBLISHED"], query="port 3", before=None, limit=10)
    assert [c.title for c in found] == ["Docker port 3"]
    # LIKE wildcards in the query are literal.
    assert await store.list_cards(cm, channel_ids=[ch], statuses=["PUBLISHED"], query="%", before=None, limit=10) == []

    extra = uid()
    merged = await store.merge_card(
        ids[0],
        question="Q mới",
        answer_md="Map 5434:5432",
        tags=["docker", "compose"],
        sources=[extra],
        status="PUBLISHED",
        confidence=0.95,
    )
    assert merged is not None and merged.revision == 2 and extra in merged.source_message_ids
    assert sorted(merged.tags) == ["compose", "docker"]
    changed = await store.set_cards_status([ids[0], ids[1]], "NEEDS_REVIEW", only_from=["PUBLISHED"])
    assert sorted(changed) == sorted(ids[:2])
    with pytest.raises(VersionConflict):
        await store.patch_card(ids[2], expected_version=99, title="x", answer_md=None, tags=None, status=None)
    p = await store.patch_card(ids[2], expected_version=1, title="Sửa", answer_md=None, tags=None, status="ARCHIVED")
    assert p.version == 2 and p.revision == 2 and p.status == "ARCHIVED"


async def test_stats_count_one_window(store: Store) -> None:
    ch, cm = uid(), uid()
    a = await question(store, ch, cm)
    await question(store, ch, cm, seq=2)
    await store.claim_due()
    s = await store.save_suggestion(new_suggestion(a, ch, cm))
    assert s is not None
    await store.mark_published(s.id, uid(), "DELIVERED")
    for v in ("HELPFUL", "WRONG", "NOT_HELPFUL"):
        await store.record_feedback(s.id, uid(), v)
    now = datetime.now(UTC)
    st = await store.stats(cm, now - timedelta(days=1), now + timedelta(minutes=1))
    assert st.questions == 2 and st.suggested == 1 and st.public_replies == 1
    assert st.helpful == 1 and st.not_helpful == 2


def vec(*xs: float) -> list[float]:
    v = list(xs) + [0.0] * (8 - len(xs))
    n = math.sqrt(sum(x * x for x in v)) or 1.0
    return [x / n for x in v]


async def test_card_index_filters_scope_and_status(card_index: CardIndex) -> None:
    cm, ch, private = uid(), uid(), uid()
    pub, priv, draft = uid(), uid(), uid()
    await card_index.upsert(
        card_id=pub, community_id=cm, channel_id=ch, status="PUBLISHED", text="docker port 5432", embedding=vec(1, 0.1)
    )
    await card_index.upsert(
        card_id=priv,
        community_id=cm,
        channel_id=private,
        status="PUBLISHED",
        text="docker port 5432 secret",
        embedding=vec(1, 0.1),
    )
    await card_index.upsert(
        card_id=draft, community_id=cm, channel_id=ch, status="DRAFT", text="docker port draft", embedding=vec(1, 0.12)
    )
    hits = await card_index.search(community_id=cm, channel_ids=[ch], vector=vec(1, 0.1), text="docker", k=3)
    assert [h.card_id for h in hits] == [pub] and hits[0].score > 0.99
    lexical = await card_index.search(community_id=cm, channel_ids=[ch, private], vector=None, text="secret", k=3)
    assert [h.card_id for h in lexical] == [priv] and lexical[0].score == 0.0
    await card_index.set_status(pub, cm, "STALE")
    await card_index.es.indices.refresh(index="glitch-qa-cards")
    assert await card_index.search(community_id=cm, channel_ids=[ch], vector=vec(1, 0.1), text="docker", k=3) == []
    every = await card_index.search(
        community_id=cm, channel_ids=[ch], vector=vec(1, 0.1), text="docker", k=3, statuses=("STALE", "DRAFT")
    )
    assert sorted(h.card_id for h in every) == sorted([pub, draft])
    # No vector at all (embedder down) is still indexable and found lexically.
    plain = uid()
    await card_index.upsert(
        card_id=plain, community_id=cm, channel_id=ch, status="PUBLISHED", text="voice echo fix", embedding=None
    )
    got = await card_index.search(community_id=cm, channel_ids=[ch], vector=None, text="echo", k=3)
    assert [h.card_id for h in got] == [plain]
