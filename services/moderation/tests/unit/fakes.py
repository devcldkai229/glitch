"""In-memory ports for the use cases."""

from __future__ import annotations

import uuid
from collections.abc import Sequence
from dataclasses import replace
from datetime import UTC, datetime
from typing import Any

from glitch_ai.clients.community import ChannelDecision, ChannelDirectory, CommunityDecision
from glitch_ai.clients.http import NotFound, Unavailable
from glitch_ai.events.sqs import EventEnvelope, Received
from moderation.adapters.postgres.store import VersionConflict
from moderation.application.ports import Filed, FindingRow, Subject, Summary
from moderation.domain.classifier import Classifier
from moderation.domain.policy import Finding, Settings

LABELS = ("ok", "spam", "insult", "harassment", "threat")


def uid() -> str:
    return str(uuid.uuid4())


class FakeEmbedder:
    """Text -> label scores: 'insult=0.7 …' becomes a vector the classifier reads back."""

    def __init__(self) -> None:
        self.calls: list[list[str]] = []
        self.fail = False

    async def embed(self, texts: list[str], kind: Any) -> list[list[float]]:
        self.calls.append(texts)
        if self.fail:
            raise TimeoutError
        return [[1.0]] * len(texts)


class ScriptedClassifier(Classifier):
    """Returns the scripted probabilities instead of computing them."""

    def __init__(self, **bad: float) -> None:
        super().__init__("test.v1", "fake", LABELS, [[0.0, 0.0]] * len(LABELS))
        self.probs = {"ok": 1.0 - sum(bad.values()), **{k: bad.get(k, 0.0) for k in LABELS[1:]}}

    def predict(self, vector: Sequence[float]) -> Any:
        from moderation.domain.classifier import Verdict

        return Verdict(dict(self.probs))


class FakeJudge:
    def __init__(self, answer: str | Exception | None = None) -> None:
        self.answer = answer
        self.asked: list[str] = []

    async def judge(self, text: str) -> str | None:
        self.asked.append(text)
        if isinstance(self.answer, Exception):
            raise self.answer
        return self.answer


class FakeCommunity:
    def __init__(self) -> None:
        self.directory = ChannelDirectory("ACTIVE", (), True, frozenset())
        self.moderators: set[str] = set()
        self.managers: set[str] = set()
        self.members: set[str] = set()
        self.error: Exception | None = None

    async def list_channels(self, community_id: str) -> ChannelDirectory:
        if self.error:
            raise self.error
        return self.directory

    async def check(self, user_id: str, channel_id: str, need: Sequence[str] = ()) -> ChannelDecision:
        assert tuple(need) == ("MANAGE_MESSAGES",)
        return ChannelDecision(user_id in self.moderators, "c", "TEXT")

    async def community_check(self, user_id: str, community_id: str, need: Sequence[str]) -> CommunityDecision:
        assert tuple(need) == ("MANAGE_COMMUNITY",)
        member = user_id in self.members or user_id in self.managers
        return CommunityDecision(user_id in self.managers, False, "ACTIVE" if member else "NONE")


class FakeMessaging:
    def __init__(self) -> None:
        self.filed: list[tuple[Subject, Finding]] = []
        self.answer: Filed | Exception = Filed(True, False, False)

    async def moderate(self, s: Subject, f: Finding) -> Filed:
        if isinstance(self.answer, Exception):
            raise self.answer
        self.filed.append((s, f))
        return replace(self.answer, hidden=f.action == "HIDE")

    def gone(self) -> None:
        self.answer = NotFound("gone")

    def down(self) -> None:
        self.answer = Unavailable("down")


class FakeFlood:
    def __init__(self, n: int = 1) -> None:
        self.n = n

    async def repeats(self, s: Subject) -> int:
        return self.n


class FakeStore:
    def __init__(self) -> None:
        self.saved: dict[str, Settings] = {}
        self.found: list[tuple[Subject, Finding]] = []
        self.outcomes: list[tuple[str, str, int | None]] = []
        self.forgotten: list[tuple[str, str]] = []

    async def ping(self) -> bool:
        return True

    async def settings(self, community_id: str) -> Settings:
        return self.saved.get(community_id, Settings(community_id=community_id))

    async def put_settings(self, s: Settings, *, updated_by: str) -> Settings:
        if (await self.settings(s.community_id)).version != s.version:
            raise VersionConflict
        self.saved[s.community_id] = replace(s, version=s.version + 1, updated_by=updated_by)
        return self.saved[s.community_id]

    async def add_finding(self, s: Subject, f: Finding) -> bool:
        self.found.append((s, f))
        return True

    async def set_outcome(self, message_id: str, outcome: str, *, revision: int | None = None) -> list[str]:
        self.outcomes.append((message_id, outcome, revision))
        return ["RULE"]

    async def findings(self, community_id: str, before: Any, limit: int) -> list[FindingRow]:
        now = datetime.now(UTC)
        return [FindingRow(uid(), uid(), uid(), "RULE", "spam", 0.9, "FLAG", None, now) for _ in range(limit)]

    async def summary(self, community_id: str) -> Summary:
        return Summary(flagged=len(self.found))

    async def forget_author(self, user_id: str) -> None:
        self.forgotten.append(("author", user_id))

    async def forget_community(self, community_id: str) -> None:
        self.forgotten.append(("community", community_id))


def event(event_type: str, payload: dict[str, Any], *, occurred_at: str = "2026-12-26T10:00:00Z") -> Received:
    env = EventEnvelope(event_id=uid(), event_type=event_type, occurred_at=occurred_at, payload=payload)
    return Received(message_id=uid(), receipt="r", envelope=env)
