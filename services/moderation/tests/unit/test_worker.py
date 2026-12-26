"""The event consumer: whose messages it reads, what it retries, what it learns."""

from __future__ import annotations

from typing import Any

import pytest

from glitch_ai.clients.community import ChannelDirectory
from glitch_ai.clients.errors import AuthorityUnavailable
from moderation.application.cascade import Cascade
from moderation.application.ports import Filed
from moderation.application.worker import ASSISTANT_ID, Worker
from moderation.domain.policy import Settings
from tests.unit.fakes import (
    FakeCommunity,
    FakeEmbedder,
    FakeFlood,
    FakeJudge,
    FakeMessaging,
    FakeStore,
    ScriptedClassifier,
    event,
    uid,
)

COMMUNITY, CHANNEL, AUTHOR = uid(), uid(), uid()


class Rig:
    def __init__(self, mode: str = "AUTO_HIDE", **kw: Any) -> None:
        self.store, self.community = FakeStore(), FakeCommunity()
        self.messaging, self.embedder = FakeMessaging(), FakeEmbedder()
        self.store.saved[COMMUNITY] = Settings(COMMUNITY, mode=mode, blocked_words=("cấm",), version=1)  # type: ignore[arg-type]
        self.worker = Worker(
            store=self.store,  # type: ignore[arg-type]
            cascade=Cascade(ScriptedClassifier(threat=0.99), self.embedder, FakeJudge("threat")),
            community=self.community,
            messaging=self.messaging,
            flood=FakeFlood(),
            **kw,
        )

    async def send(self, body: str | None = "nội dung", event_type: str = "message.created", **p: Any) -> bool:
        r = event(
            event_type,
            {
                "id": uid(),
                "community_id": COMMUNITY,
                "channel_id": CHANNEL,
                "author_id": AUTHOR,
                "body": body,
                "content_revision": 1,
                **p,
            },
        )
        return await self.worker.handle([r]) == {r.message_id}


async def test_files_what_it_finds() -> None:
    r = Rig()
    assert await r.send()
    s, f = r.messaging.filed[0]
    assert (s.channel_id, s.author_id, f.category, f.action) == (CHANNEL, AUTHOR, "threat", "HIDE")
    assert len(r.store.found) == 1


@pytest.mark.parametrize(
    "extra",
    [
        {"direct_conversation_id": uid(), "community_id": None},
        {"direct_conversation_id": uid()},
        {"author_id": ASSISTANT_ID},
        {"body": None},
        {"body": ""},
    ],
)
async def test_never_reads_direct_messages_the_assistant_or_hidden_text(extra: dict[str, Any]) -> None:
    r = Rig()
    assert await r.send(**extra)
    assert r.messaging.filed == [] and r.embedder.calls == []


async def test_off_reads_nothing() -> None:
    r = Rig(mode="OFF")
    assert await r.send("từ cấm") and r.embedder.calls == [] and r.messaging.filed == []
    r = Rig(enabled=False)
    assert await r.send("từ cấm") and r.messaging.filed == []


@pytest.mark.parametrize("how", ["community", "channel", "service"])
async def test_without_ai_consent_only_the_rules_run(how: str) -> None:
    r = Rig(ai_enabled=how != "service")
    off = frozenset({CHANNEL}) if how == "channel" else frozenset()
    r.community.directory = ChannelDirectory("ACTIVE", (), how != "community", off)
    assert await r.send("mình sẽ tìm đến nhà bạn")
    assert r.embedder.calls == [] and r.messaging.filed == []
    assert await r.send("từ cấm")
    assert r.messaging.filed[0][1].stage == "RULE"


async def test_moderators_are_not_in_their_own_queue() -> None:
    r = Rig()
    r.community.moderators.add(AUTHOR)
    assert await r.send() and r.messaging.filed == [] and r.store.found == []


async def test_stale_and_gone_messages_are_done() -> None:
    r = Rig()
    r.messaging.answer = Filed(False, False, True)
    assert await r.send() and r.store.found == []
    r.messaging.gone()
    assert await r.send() and r.store.found == []


async def test_a_dependency_that_is_down_means_again_later() -> None:
    r = Rig()
    r.messaging.down()
    assert not await r.send() and r.store.found == []
    r = Rig()
    r.community.error = AuthorityUnavailable("down")
    assert not await r.send()


async def test_one_bad_event_does_not_lose_the_batch() -> None:
    r = Rig()
    bad = event(
        "message.created",
        {"id": uid(), "community_id": COMMUNITY, "channel_id": CHANNEL, "body": "x", "content_revision": "abc"},
    )
    good = event(
        "message.created",
        {"id": uid(), "community_id": COMMUNITY, "channel_id": CHANNEL, "author_id": AUTHOR, "body": "y"},
    )
    assert await r.worker.handle([bad, good]) == {good.message_id}


async def test_learns_from_people_and_forgets_on_request() -> None:
    r = Rig()
    mid = uid()
    assert await r.send(event_type="message.report_resolved", id=mid, state="DISMISSED", content_revision=3)
    assert await r.send(event_type="message.report_resolved", id=mid, state="ACTIONED", content_revision=3)
    assert await r.send(event_type="message.deleted", id=mid, reason="MODERATOR")
    assert await r.send(event_type="message.deleted", id=uid(), reason="AUTHOR")
    assert r.store.outcomes == [(mid, "OVERTURNED", 3), (mid, "UPHELD", 3), (mid, "UPHELD", None)]
    assert await r.send(event_type="message.author_purged")
    assert await r.send(event_type="community.deleting")
    assert r.store.forgotten == [("author", AUTHOR), ("community", COMMUNITY)]


async def test_withdrawn_consent_counts_at_once() -> None:
    r = Rig()
    assert await r.send() and len(r.messaging.filed) == 1
    r.community.directory = ChannelDirectory("ACTIVE", (), False, frozenset())
    assert await r.send(event_type="community.ai_settings_changed")
    assert await r.send() and len(r.messaging.filed) == 1
