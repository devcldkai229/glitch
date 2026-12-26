"""What the use cases need from the outside, as protocols (tests use fakes)."""

from __future__ import annotations

from collections.abc import Sequence
from dataclasses import dataclass
from datetime import datetime
from typing import Any, Protocol

from catchup.adapters.outbound.clients import ReadState
from glitch_ai.clients.community import ChannelDecision, ChannelDirectory, ReadableChannels
from glitch_ai.clients.messaging import MessageRow, RangePage


class Messages(Protocol):
    async def batch_get(self, ids: Sequence[str]) -> dict[str, MessageRow]: ...

    async def range(
        self,
        channel_id: str,
        after_seq: int,
        *,
        before_seq: int | None = None,
        limit: int = 200,
        reactions: bool = False,
    ) -> RangePage: ...

    async def last_seqs(self, channel_ids: Sequence[str]) -> dict[str, int]: ...


class Cursors(Protocol):
    async def read_states(self, user_id: str, channel_ids: Sequence[str]) -> list[ReadState]: ...


class Community(Protocol):
    async def readable_channels(
        self, user_id: str, community_id: str, need: Sequence[str] = ...
    ) -> ReadableChannels: ...

    async def list_channels(self, community_id: str) -> ChannelDirectory: ...

    async def check(self, user_id: str, channel_id: str, need: Sequence[str] = ...) -> ChannelDecision: ...


@dataclass(frozen=True)
class LlmResult:
    parsed: dict[str, Any]
    provider: str
    model_id: str
    input_tokens: int | None
    output_tokens: int | None


class Llm(Protocol):
    async def json(self, task: str, *, system: str, user: str, schema: dict[str, Any]) -> LlmResult: ...


class Events(Protocol):
    enabled: bool

    async def publish(
        self,
        *,
        event_id: str,
        event_type: str,
        community_id: str,
        occurred_at: datetime,
        payload: dict[str, Any],
        traceparent: str | None,
    ) -> None: ...
