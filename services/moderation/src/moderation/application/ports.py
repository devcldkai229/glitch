"""What the use cases need from the outside."""

from __future__ import annotations

from collections.abc import Sequence
from dataclasses import dataclass
from datetime import datetime
from typing import Any, Protocol

from glitch_ai.clients.community import ChannelDecision, ChannelDirectory, CommunityDecision
from moderation.domain.policy import Finding, Settings


@dataclass(frozen=True)
class Subject:
    """One text of one message."""

    community_id: str
    channel_id: str
    message_id: str
    content_revision: int
    author_id: str | None
    text: str
    sent_at: datetime | None = None


@dataclass(frozen=True)
class Filed:
    filed: bool
    hidden: bool
    stale: bool


@dataclass(frozen=True)
class FindingRow:
    id: str
    channel_id: str
    message_id: str
    stage: str
    category: str
    score: float
    action: str
    outcome: str | None
    created_at: datetime

    def to_json(self) -> dict[str, Any]:
        return {**self.__dict__, "score": round(self.score, 3), "created_at": self.created_at.isoformat()}


@dataclass(frozen=True)
class Summary:
    """The last 30 days of a community."""

    flagged: int = 0
    hidden: int = 0
    upheld: int = 0
    overturned: int = 0
    waiting: int = 0


class Embedder(Protocol):
    async def embed(self, texts: list[str], kind: Any) -> list[list[float]]: ...


class Judge(Protocol):
    async def judge(self, text: str) -> str | None:
        """The category, or None for "not a violation". Raises when it cannot answer."""


class Community(Protocol):
    async def list_channels(self, community_id: str) -> ChannelDirectory: ...

    async def check(self, user_id: str, channel_id: str, need: Sequence[str] = ...) -> ChannelDecision: ...

    async def community_check(self, user_id: str, community_id: str, need: Sequence[str]) -> CommunityDecision: ...


class Messaging(Protocol):
    async def moderate(self, s: Subject, f: Finding) -> Filed: ...


class SettingsStore(Protocol):
    async def settings(self, community_id: str) -> Settings: ...


class FloodCounter(Protocol):
    async def repeats(self, s: Subject) -> int:
        """How many times this author sent this text in this community in the last minute."""
