from __future__ import annotations

from qa.application.detector import Detector
from tests.unit.fakes import FakeCommunity, FakeLlm, FakeMessages, FakeStore, msg, uid


def setup() -> tuple[Detector, FakeStore, FakeMessages, FakeCommunity, FakeLlm, str, str]:
    store, messages, llm = FakeStore(), FakeMessages(), FakeLlm()
    community_id, channel = uid(), uid()
    community = FakeCommunity(channel_community={channel: community_id})
    det = Detector(store=store, messages=messages, community=community, llm=llm)  # type: ignore[arg-type]
    return det, store, messages, community, llm, community_id, channel


async def test_queues_new_questions_once_and_skips_history() -> None:
    det, store, messages, _, _, community_id, channel = setup()
    old = msg(channel, 1, "Làm sao để đổi avatar?")
    messages.add(old)
    store.set_config(channel, community_id, "SUGGEST")
    # First poll: no cursor yet -> start at the head, history is never scanned.
    await det.poll_once()
    assert store.questions == {}
    q = msg(channel, 2, "Cài Docker bị lỗi port 5432 thì sửa sao?")
    chatter = msg(channel, 3, "ok cảm ơn")
    messages.add(q, chatter)
    r = await det.poll_once()
    assert r.queued == 1 and list(store.questions) == [q.id]
    assert store.cursor[channel] == 3
    # Re-poll (cursor reset by a crash) is idempotent on message_id.
    store.cursor[channel] = 1
    r = await det.poll_once()
    assert r.queued == 0 and len(store.questions) == 1


async def test_off_and_ai_consent_off_queue_nothing() -> None:
    det, store, messages, community, _, community_id, channel = setup()
    store.set_config(channel, community_id, "OFF")
    store.cursor[channel] = 0
    messages.add(msg(channel, 1, "Làm sao để bật voice chat?"))
    assert (await det.poll_once()).queued == 0

    store.set_config(channel, community_id, "SUGGEST")
    community.ai_enabled = False
    r = await det.poll_once()
    assert r.queued == 0 and store.cursor[channel] == 1  # cursor still moves: no backlog later


async def test_public_reply_waits_public_delay() -> None:
    det, store, messages, _, _, community_id, channel = setup()
    store.set_config(channel, community_id, "PUBLIC_REPLY", delay=120)
    store.cursor[channel] = 0
    q = msg(channel, 1, "Có ai biết cách bật 2FA không?")
    messages.add(q)
    await det.poll_once()
    stored = store.questions[q.id]
    assert stored.mode == "PUBLIC_REPLY"
    assert (stored.due_at - stored.created_at).total_seconds() == 120


async def test_ambiguous_messages_use_the_classifier_and_fail_quiet() -> None:
    det, store, messages, _, llm, community_id, channel = setup()
    store.set_config(channel, community_id, "SUGGEST")
    store.cursor[channel] = 0
    a = msg(channel, 1, "mình bị mất kết nối liên tục từ tối qua")
    messages.add(a)
    llm.fail = True  # model down -> not a question
    await det.poll_once()
    assert store.questions == {}
    b = msg(channel, 2, "mình bị văng khỏi voice liên tục từ tối qua")
    messages.add(b)
    llm.fail = False
    llm.respond("qa.classify", {"is_question": True, "topic": "voice"})
    await det.poll_once()
    assert list(store.questions) == [b.id]
