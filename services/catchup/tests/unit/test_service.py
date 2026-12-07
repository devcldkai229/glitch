from __future__ import annotations

from dataclasses import dataclass
from datetime import date

import pytest

from catchup.adapters.postgres.store import DailyRun, VersionConflict
from catchup.application.service import AiDisabled, CatchupService, InvalidInput, NotFoundError
from catchup.application.summarizer import Summarizer
from catchup.application.worker import OutboxRelay, Warmer
from tests.unit.fakes import FakeCommunity, FakeCursors, FakeEvents, FakeLlm, FakeMessages, FakeStore, msg, uid


@dataclass
class World:
    store: FakeStore
    messages: FakeMessages
    cursors: FakeCursors
    community: FakeCommunity
    llm: FakeLlm
    svc: CatchupService
    cid: str
    ch: str
    other: str
    alice: str
    bob: str


def world(n: int = 120) -> World:
    store, messages, llm = FakeStore(), FakeMessages(), FakeLlm()
    cursors = FakeCursors(messages)
    cid, ch, other, alice, bob = uid(), uid(), uid(), uid(), uid()
    community = FakeCommunity(
        readable={(alice, cid): {ch, other}, (bob, cid): {ch, other}}, channels={cid: [ch, other]}
    )
    for seq in range(1, n + 1):
        messages.add(msg(ch, seq, f"message {seq} about the deadline", author=uid()))
    for seq in range(1, 31):
        messages.add(msg(other, seq, f"other {seq}"))
    summarizer = Summarizer(store=store, messages=messages, llm=llm)  # type: ignore[arg-type]
    svc = CatchupService(
        store=store,  # type: ignore[arg-type]
        community=community,
        messages=messages,
        cursors=cursors,
        llm=llm,
        summarizer=summarizer,
    )
    return World(store, messages, cursors, community, llm, svc, cid, ch, other, alice, bob)


async def test_little_unread_makes_no_model_call() -> None:
    w = world()
    w.cursors.read[(w.alice, w.ch)] = 115
    w.cursors.read[(w.alice, w.other)] = 30
    out = await w.svc.catchup(w.alice, w.cid)
    assert out["quiet"] and out["digest_id"] is None and out["unread_total"] == 5
    assert w.llm.calls == {}


async def test_closed_segments_are_summarised_once_for_everyone() -> None:
    w = world()
    w.cursors.read[(w.alice, w.ch)] = 30  # segments 0 (from 31), 1, 2 (open)
    w.cursors.read[(w.bob, w.ch)] = 60  # segments 1, 2
    w.cursors.read[(w.alice, w.other)] = w.cursors.read[(w.bob, w.other)] = 30
    a = await w.svc.catchup(w.alice, w.cid)
    first = w.llm.calls["catchup.segment"]
    b = await w.svc.catchup(w.bob, w.cid)
    assert first == 3
    assert w.llm.calls["catchup.segment"] == first  # bob reused 1 (closed) and 2 (open, fresh)
    assert a["digest_id"] and b["digest_id"] and a["digest_id"] != b["digest_id"]
    # Every entry cites real messages; the composer's invented ref is gone.
    assert all(h["message_ids"] for h in a["highlights"]) and all(h["title"] != "made up" for h in a["highlights"])
    assert a["generated_by"] == "model"


async def test_cached_digest_rechecks_access_and_deleted_sources() -> None:
    w = world()
    w.cursors.read[(w.alice, w.ch)] = 60
    w.cursors.read[(w.alice, w.other)] = 0
    first = await w.svc.catchup(w.alice, w.cid)
    assert {c["channel_id"] for c in first["channels"]} == {w.ch, w.other}
    calls = dict(w.llm.calls)

    # Lost access to `other`: the same cached digest is served without it.
    w.community.readable[(w.alice, w.cid)] = {w.ch}
    w.cursors.read[(w.alice, w.other)] = 30  # (not readable anyway)
    again = await w.svc.catchup(w.alice, w.cid)
    assert all(c["channel_id"] == w.ch for c in again["channels"])
    assert all(h.get("channel_id") != w.other for h in again["highlights"])

    # A cited message is deleted: it is never served.
    cited = again["channels"][0]["bullets"][0]["message_ids"][0]
    w.messages.delete(cited)
    third = await w.svc.catchup(w.alice, w.cid)
    served = [m for c in third["channels"] for b in c["bullets"] for m in b["message_ids"]]
    assert cited not in served
    assert w.llm.calls.get("catchup.compose", 0) >= calls.get("catchup.compose", 0)


async def test_scope_errors() -> None:
    w = world()
    with pytest.raises(NotFoundError):
        await w.svc.catchup(uid(), w.cid)
    w.community.ai_enabled = False
    with pytest.raises(AiDisabled):
        await w.svc.catchup(w.alice, w.cid)


async def test_compose_failure_serves_the_deterministic_digest() -> None:
    w = world()
    w.llm.fail.add("catchup.compose")
    out = await w.svc.catchup(w.alice, w.cid)
    assert out["generated_by"] == "fallback" and out["highlights"] and out["digest_id"]


async def test_mentions_and_announcements_rank_first() -> None:
    w = world(n=0)
    me = w.alice
    for seq in range(1, 21):
        body = f"<@{me}> please review" if seq == 20 else f"chatter {seq}"
        w.messages.add(msg(w.ch, seq, body))
    w.community.announcements.add(w.other)
    out = await w.svc.catchup(me, w.cid)
    assert out["highlights"][0]["channel_id"] == w.other  # announcement +3
    ov = await w.svc.overview(me, [w.cid, uid()])
    assert len(ov) == 1 and ov[0]["mentions"] == 1 and ov[0]["unread"] == 50 and ov[0]["worth_catching_up"]


async def test_settings_validate_and_compare_and_set() -> None:
    w = world()
    s = await w.svc.put_settings(
        w.alice,
        daily_enabled=True,
        delivery_local_time="07:30",
        timezone="Asia/Ho_Chi_Minh",
        language="vi",
        if_match=None,
    )
    assert s.version == 1
    with pytest.raises(VersionConflict):
        await w.svc.put_settings(
            w.alice, daily_enabled=False, delivery_local_time="07:30", timezone="UTC", language="en", if_match=7
        )
    for bad in (
        {"delivery_local_time": "23:50"},
        {"delivery_local_time": "07:10"},
        {"delivery_local_time": "x"},
        {"timezone": "Mars/Base"},
        {"language": "fr"},
    ):
        args = {"delivery_local_time": "07:30", "timezone": "UTC", "language": "vi", **bad}
        with pytest.raises(InvalidInput):
            await w.svc.put_settings(w.alice, daily_enabled=True, if_match=1, **args)


async def test_feedback_only_on_own_digest() -> None:
    w = world()
    d = await w.svc.catchup(w.alice, w.cid)
    await w.svc.feedback(w.alice, d["digest_id"], -1, "MISSED_IMPORTANT")
    with pytest.raises(NotFoundError):
        await w.svc.feedback(w.bob, d["digest_id"], 1, None)
    with pytest.raises(InvalidInput):
        await w.svc.feedback(w.alice, d["digest_id"], 1, "BORING")


async def test_daily_run_builds_digests_and_queues_one_event() -> None:
    w = world()
    await w.store.touch_open(w.alice, [w.cid])
    run = DailyRun(w.alice, date(2026, 12, 7), "PENDING", [], 1)
    assert await w.svc.run_daily(run) == "DONE"
    (event,) = w.store.outbox
    assert event["event_type"] == "catchup.digest_ready" and event["payload"]["user_id"] == w.alice
    day = await w.svc.daily(w.alice, date(2026, 12, 7))
    assert day["state"] == "DONE" and len(day["digests"]) == 1 and day["digests"][0]["kind"] == "DAILY"
    # Bob opened nothing: skipped, no event.
    assert await w.svc.run_daily(DailyRun(w.bob, date(2026, 12, 7), "PENDING", [], 1)) == "SKIPPED"
    assert len(w.store.outbox) == 1
    # Alice left the community since: the daily digest is not served to her.
    w.community.readable[(w.alice, w.cid)] = set()
    assert (await w.svc.daily(w.alice, date(2026, 12, 7)))["digests"] == []


async def test_warmer_summarises_closed_segments_and_purges_ai_off() -> None:
    w = world()
    await w.store.touch_open(w.alice, [w.cid])
    warmer = Warmer(store=w.store, community=w.community, messages=w.messages, summarizer=w.svc.summarizer)  # type: ignore[arg-type]
    assert await warmer.run_once(budget=10) == 2  # ch: segments 0 and 1 closed; other: none closed
    assert await warmer.run_once(budget=10) == 0  # already cached
    w.community.ai_enabled = False
    await warmer.run_once()
    assert w.store.purged == [w.cid]


async def test_outbox_relay_publishes_and_survives_failure() -> None:
    events = FakeEvents()

    class Rows(FakeStore):
        def __init__(self) -> None:
            super().__init__()
            self.done: list[object] = []
            self.retried: list[object] = []

        async def outbox_batch(self, limit: int = 20) -> list[dict[str, object]]:
            from datetime import UTC, datetime

            return [
                {
                    "id": "e1",
                    "event_type": "catchup.digest_ready",
                    "community_id": "c",
                    "payload": '{"user_id": "u"}',
                    "traceparent": None,
                    "created_at": datetime.now(UTC),
                }
            ]

        async def outbox_done(self, event_id: object) -> None:
            self.done.append(event_id)

        async def outbox_retry(self, event_id: object, backoff_s: float) -> None:
            self.retried.append(event_id)

        async def outbox_pending(self) -> int:
            return 0

    store = Rows()
    relay = OutboxRelay(store=store, events=events)  # type: ignore[arg-type]
    assert await relay.run_once() == 1
    assert events.published[0]["payload"] == {"user_id": "u"} and store.done == ["e1"]

    async def boom(**_: object) -> None:
        raise RuntimeError("sns down")

    events.publish = boom  # type: ignore[method-assign]
    await relay.run_once()
    assert store.retried == ["e1"]
