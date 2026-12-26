"""What the use cases need from the outside, as protocols (tests use fakes)."""

from __future__ import annotations

from collections.abc import Sequence
from dataclasses import dataclass
from typing import Any, Protocol

from glitch_ai.clients.community import ChannelDecision, ChannelDirectory, CommunityDecision, ReadableChannels
from glitch_ai.clients.messaging import MessageRow, RangePage
from qa.adapters.es.cards import CardHit
from qa.adapters.outbound.clients import Evidence, PostedBotMessage


class Messages(Protocol):
    async def batch_get(self, ids: Sequence[str]) -> dict[str, MessageRow]: ...

    async def range(
        self, channel_id: str, after_seq: int, *, before_seq: int | None = None, limit: int = 200
    ) -> RangePage: ...

    async def last_seqs(self, channel_ids: Sequence[str]) -> dict[str, int]: ...


class Community(Protocol):
    async def readable_channels(
        self, user_id: str, community_id: str, need: Sequence[str] = ...
    ) -> ReadableChannels: ...

    async def member_channels(self, community_id: str) -> frozenset[str]: ...

    async def list_channels(self, community_id: str) -> ChannelDirectory: ...

    async def check(self, user_id: str, channel_id: str, need: Sequence[str] = ...) -> ChannelDecision: ...

    async def community_check(self, user_id: str, community_id: str, need: Sequence[str]) -> CommunityDecision: ...


class Retriever(Protocol):
    async def retrieve(
        self, user_id: str, community_id: str, query: str, *, channel_ids: list[str], k: int = 6
    ) -> list[Evidence]: ...


class Bot(Protocol):
    async def post(
        self, *, channel_id: str, reply_to_id: str, client_message_id: str, body: str
    ) -> PostedBotMessage: ...

    async def retract(self, channel_id: str, message_id: str) -> bool: ...


class Realtime(Protocol):
    async def suggestion(self, asker_id: str, channel_id: str, community_id: str, payload: dict[str, Any]) -> None: ...


class Cards(Protocol):
    async def search(
        self,
        *,
        community_id: str,
        channel_ids: Sequence[str],
        vector: list[float] | None,
        text: str,
        k: int = 3,
        statuses: Sequence[str] = ...,
    ) -> list[CardHit]: ...

    async def upsert(
        self,
        *,
        card_id: str,
        community_id: str,
        channel_id: str,
        status: str,
        text: str,
        embedding: list[float] | None,
    ) -> None: ...

    async def set_status(self, card_id: str, community_id: str, status: str) -> None: ...


@dataclass(frozen=True)
class LlmResult:
    parsed: dict[str, Any]
    provider: str
    model_id: str
    input_tokens: int
    output_tokens: int


class Llm(Protocol):
    async def json(self, task: str, *, system: str, user: str, schema: dict[str, Any]) -> LlmResult: ...

    async def embed_query(self, text: str) -> list[float] | None: ...

    async def embed_document(self, text: str) -> list[float] | None: ...
