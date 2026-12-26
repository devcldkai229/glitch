from __future__ import annotations

from dataclasses import dataclass

from qa.adapters.es.cards import CardHit
from qa.adapters.outbound.clients import Evidence
from qa.application.answerer import Answerer
from tests.unit.fakes import (
    FakeBot,
    FakeCards,
    FakeCommunity,
    FakeLlm,
    FakeMessages,
    FakeRealtime,
    FakeRetriever,
    FakeStore,
    msg,
    uid,
)

TOP = 2 / 61  # best RRF score


@dataclass
class World:
    answerer: Answerer
    store: FakeStore
    messages: FakeMessages
    community: FakeCommunity
    retriever: FakeRetriever
    cards: FakeCards
    llm: FakeLlm
    bot: FakeBot
    realtime: FakeRealtime
    community_id: str
    channel: str
    private: str
    asker: str


def world(mode: str = "SUGGEST") -> World:
    store, messages, retriever, cards, llm, bot, rt = (
        FakeStore(),
        FakeMessages(),
        FakeRetriever(),
        FakeCards(),
        FakeLlm(),
        FakeBot(),
        FakeRealtime(),
    )
    community_id, channel, private, asker = uid(), uid(), uid(), uid()
    community = FakeCommunity(channel_community={channel: community_id, private: community_id})
    community.grant_read(asker, channel)
    community.grant_read(asker, private)
    store.set_config(channel, community_id, mode, delay=0)
    a = Answerer(
        store=store,  # type: ignore[arg-type]
        messages=messages,
        community=community,
        retriever=retriever,
        cards=cards,
        llm=llm,
        bot=bot,
        realtime=rt,
    )
    return World(a, store, messages, community, retriever, cards, llm, bot, rt, community_id, channel, private, asker)


async def ask(w: World, body: str = "Cài Docker bị lỗi port 5432 thì sửa sao?", seq: int = 10) -> str:
    q = msg(w.channel, seq, body, author=w.asker)
    w.messages.add(q)
    await w.store.insert_question(
        message_id=q.id,
        community_id=w.community_id,
        channel_id=w.channel,
        asker_id=w.asker,
        seq=seq,
        mode=w.store.configs[w.channel].mode,
        score=0.9,
        delay_s=0,
    )
    return q.id


def evidence(channel: str, text: str = "Đổi mapping thành 5433:5432", score: float = TOP) -> Evidence:
    return Evidence(ref="", channel_id=channel, message_ids=(uid(),), anchor_message_id=None, text=text, score=score)


def good_answer(refs: str = "[E1]", conf: float = 0.9) -> dict[str, object]:
    return {"answerable": True, "confidence": conf, "answer_md": f"Đổi port sang 5433 {refs}.", "citations": []}


async def test_no_evidence_means_no_model_call() -> None:
    w = world()
    mid = await ask(w)
    await w.answerer.run_once()
    assert w.store.questions[mid].state == "SKIPPED"
    assert w.store.reasons[mid] == "no_evidence"
    assert w.llm.calls == []


async def test_suggest_delivers_privately_with_private_evidence() -> None:
    w = world("SUGGEST")
    mid = await ask(w)
    w.retriever.evidence = [evidence(w.private)]
    w.llm.respond("qa.answer", good_answer())
    await w.answerer.run_once()
    assert w.store.questions[mid].state == "SUGGESTED"
    assert w.bot.posts == {}
    assert len(w.realtime.sent) == 1
    to, payload = w.realtime.sent[0]
    assert to == w.asker and payload["message_id"] == mid
    assert payload["sources"][0]["channel_id"] == w.private
    # SUGGEST may use every channel the asker reads.
    assert sorted(w.retriever.calls[0]["channel_ids"]) == sorted([w.channel, w.private])


async def test_public_reply_only_uses_the_question_channel() -> None:
    w = world("PUBLIC_REPLY")
    mid = await ask(w)
    w.retriever.evidence = [evidence(w.private, "bí mật channel riêng"), evidence(w.channel)]
    w.llm.respond("qa.answer", good_answer())
    await w.answerer.run_once()
    assert w.retriever.calls[0]["channel_ids"] == [w.channel]
    assert "bí mật" not in w.llm.calls[0][1]
    (post,) = w.bot.posts.values()
    assert post["reply_to"] == mid and "[E1]" not in post["body"]
    s = next(iter(w.store.suggestions.values()))
    assert s.bot_message_id == post["id"]


async def test_public_reply_may_cite_a_channel_every_member_reads() -> None:
    w = world("PUBLIC_REPLY")
    await ask(w)
    w.community.shared = {w.private}  # open to all members after all
    w.retriever.evidence = [evidence(w.private)]
    w.llm.respond("qa.answer", good_answer())
    await w.answerer.run_once()
    assert set(w.retriever.calls[0]["channel_ids"]) == {w.channel, w.private}
    assert len(w.bot.posts) == 1


async def test_public_reply_is_dropped_when_a_cited_channel_closes_meanwhile() -> None:
    w = world("PUBLIC_REPLY")
    mid = await ask(w)
    w.community.shared, w.community.shared_later = {w.private}, set()
    w.retriever.evidence = [evidence(w.private)]
    w.llm.respond("qa.answer", good_answer())
    await w.answerer.run_once()
    assert w.bot.posts == {} and w.store.suggestions == {}
    assert w.store.reasons[mid] == "scope_changed"


async def test_public_reply_yields_to_a_human_answer() -> None:
    w = world("PUBLIC_REPLY")
    mid = await ask(w)
    w.messages.add(msg(w.channel, 11, "Đổi port là được", reply_to=mid))
    w.retriever.evidence = [evidence(w.channel)]
    w.llm.respond("qa.answer", good_answer())
    await w.answerer.run_once()
    assert w.store.questions[mid].state == "ANSWERED_BY_HUMAN"
    assert w.bot.posts == {} and w.llm.calls == []


async def test_asker_replying_to_self_is_not_a_human_answer() -> None:
    w = world("PUBLIC_REPLY")
    mid = await ask(w)
    w.messages.add(msg(w.channel, 11, "ai giúp với", author=w.asker, reply_to=mid))
    w.retriever.evidence = [evidence(w.channel)]
    w.llm.respond("qa.answer", good_answer())
    await w.answerer.run_once()
    assert w.store.questions[mid].state == "SUGGESTED"


async def test_invalid_citations_and_low_confidence_stay_silent() -> None:
    w = world()
    mid = await ask(w)
    w.retriever.evidence = [evidence(w.channel)]
    w.llm.respond("qa.answer", good_answer("[E7]"))
    await w.answerer.run_once()
    assert w.store.reasons[mid] == "no_citation"

    w2 = world()
    mid2 = await ask(w2)
    w2.retriever.evidence = [evidence(w2.channel, score=0.004)]  # weak retrieval
    w2.llm.respond("qa.answer", good_answer(conf=0.9))
    await w2.answerer.run_once()
    assert w2.store.reasons[mid2] == "low_confidence"
    assert w2.store.suggestions == {}


async def test_question_itself_is_not_evidence() -> None:
    w = world()
    mid = await ask(w)
    w.retriever.evidence = [
        Evidence(ref="", channel_id=w.channel, message_ids=(mid,), anchor_message_id=mid, text="q", score=TOP)
    ]
    await w.answerer.run_once()
    assert w.store.reasons[mid] == "no_evidence"


async def test_idempotent_suggestion_and_bot_post() -> None:
    w = world("PUBLIC_REPLY")
    mid = await ask(w)
    w.retriever.evidence = [evidence(w.channel)]
    w.llm.respond("qa.answer", good_answer())
    await w.answerer.run_once()
    # Redelivery: the question comes back (lease expired) -> no second suggestion or post.
    q = w.store.questions[mid]
    from dataclasses import replace

    w.store.questions[mid] = replace(q, state="DETECTED")
    await w.answerer.run_once()
    assert len(w.store.suggestions) == 1 and len(w.bot.posts) == 1


async def test_card_with_deleted_source_goes_stale() -> None:
    w = world()
    mid = await ask(w)
    gone = msg(w.channel, 2, None, deleted=True)
    w.messages.add(gone)
    card = w.store.add_card(w.community_id, w.channel, sources=[gone.id])
    w.cards.docs[card.id] = {"status": "PUBLISHED"}
    w.cards.hits = [CardHit(card.id, 0.97)]
    await w.answerer.run_once()
    assert w.store.cards[card.id].status == "STALE"
    assert w.cards.docs[card.id]["status"] == "STALE"
    assert w.store.reasons[mid] == "no_evidence"


async def test_card_from_unreadable_channel_is_ignored() -> None:
    w = world()
    other = uid()
    w.community.channel_community[other] = w.community_id  # the asker cannot read it
    mid = await ask(w)
    src = msg(other, 1, "answer")
    w.messages.add(src)
    card = w.store.add_card(w.community_id, other, sources=[src.id])
    w.cards.hits = [CardHit(card.id, 0.97)]
    await w.answerer.run_once()
    assert w.store.reasons[mid] == "no_evidence"


async def test_search_down_retries_then_fails() -> None:
    w = world()
    mid = await ask(w)
    w.retriever.fail = True
    for _ in range(3):
        await w.answerer.run_once()
    assert w.store.questions[mid].state == "FAILED"


async def test_lost_access_skips() -> None:
    w = world()
    mid = await ask(w)
    w.community.readable[w.asker][w.community_id] = set()
    w.retriever.evidence = [evidence(w.channel)]
    await w.answerer.run_once()
    assert w.store.reasons[mid] == "no_access"
