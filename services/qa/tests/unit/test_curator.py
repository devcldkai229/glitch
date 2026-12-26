from __future__ import annotations

from qa.adapters.es.cards import CardHit
from qa.adapters.postgres.store import CurationJob
from qa.application.curator import Curator
from tests.unit.fakes import FakeCards, FakeLlm, FakeMessages, FakeStore, msg, uid


def setup() -> tuple[Curator, FakeStore, FakeMessages, FakeCards, FakeLlm, str, str]:
    store, messages, cards, llm = FakeStore(), FakeMessages(), FakeCards(), FakeLlm()
    cur = Curator(store=store, messages=messages, cards=cards, llm=llm)  # type: ignore[arg-type]
    return cur, store, messages, cards, llm, uid(), uid()


def card(refs: list[str], *, conf: float = 0.9, secret: bool = False, answer: str = "1. Map 5433:5432") -> dict:
    return {
        "title": "Port 5432 đã bị chiếm",
        "question_canonical": "Docker báo lỗi port 5432 đang dùng?",
        "answer_steps_md": answer,
        "tags": ["Docker", "postgres"],
        "source_refs": refs,
        "confidence": conf,
        "contains_secrets": secret,
    }


async def thread(messages: FakeMessages, channel: str, answer_body: str = "Đổi sang 5433:5432") -> tuple[str, str]:
    q = msg(channel, 5, "Cài Docker bị lỗi port 5432 thì sửa sao?")
    a = msg(channel, 6, answer_body, reply_to=q.id)
    messages.add(q, a)
    return q.id, a.id


async def test_resolved_thread_becomes_a_published_card() -> None:
    cur, store, messages, cards, llm, community, channel = setup()
    qid, aid = await thread(messages, channel)
    llm.respond("qa.card.extract", card(["M1", "M2", "M9"]))
    c = await cur.handle(CurationJob(qid, community, channel, [aid], 1))
    assert c is not None and c.status == "PUBLISHED"
    assert set(c.source_message_ids) == {qid, aid}  # M9 was never given
    assert c.tags == ["docker", "postgres"]
    assert cards.docs[c.id]["status"] == "PUBLISHED"
    assert store.job_state[qid][0] == "DONE"


async def test_secret_in_thread_keeps_a_draft_out_of_the_index() -> None:
    cur, _, messages, cards, llm, community, channel = setup()
    qid, _ = await thread(messages, channel, "dùng password: hunter2hunter2 là vào được")
    llm.respond("qa.card.extract", card(["M2"], secret=False))
    c = await cur.handle(CurationJob(qid, community, channel, [], 1))
    assert c is not None and c.status == "DRAFT"
    assert c.id not in cards.docs


async def test_low_confidence_is_a_draft() -> None:
    cur, _, messages, _, llm, community, channel = setup()
    qid, _ = await thread(messages, channel)
    llm.respond("qa.card.extract", card(["M2"], conf=0.5))
    c = await cur.handle(CurationJob(qid, community, channel, [], 1))
    assert c is not None and c.status == "DRAFT"


async def test_card_citing_only_the_question_is_refused() -> None:
    cur, store, messages, _, llm, community, channel = setup()
    qid, _ = await thread(messages, channel)
    llm.respond("qa.card.extract", card(["M1"]))
    assert await cur.handle(CurationJob(qid, community, channel, [], 1)) is None
    assert store.job_state[qid] == ("DONE", None, "invalid_card")
    assert store.cards == {}


async def test_near_duplicate_merges_into_the_existing_card() -> None:
    cur, store, messages, cards, llm, community, channel = setup()
    qid, aid = await thread(messages, channel)
    old = store.add_card(community, channel, sources=[uid()])
    cards.hits = [CardHit(old.id, 0.98)]
    llm.respond("qa.card.extract", card(["M2"]))
    c = await cur.handle(CurationJob(qid, community, channel, [], 1))
    assert c is not None and c.id == old.id and c.revision == 2
    assert aid in c.source_message_ids and len(store.cards) == 1
    assert cards.searches[0]["channel_ids"] == [channel]


async def test_deleted_question_is_skipped_and_model_down_retries() -> None:
    cur, store, messages, _, llm, community, channel = setup()
    gone = msg(channel, 1, None, deleted=True)
    messages.add(gone)
    assert await cur.handle(CurationJob(gone.id, community, channel, [], 1)) is None
    assert store.job_state[gone.id][2] == "question_gone"

    qid, _ = await thread(messages, channel)
    llm.fail = True
    await cur.handle(CurationJob(qid, community, channel, [], 1))
    assert qid not in store.job_state  # released for a retry
    await cur.handle(CurationJob(qid, community, channel, [], 3))
    assert store.job_state[qid][0] == "FAILED"
