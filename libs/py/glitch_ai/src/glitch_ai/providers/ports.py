"""Capability ports for model access (GL-ADR-030).

Use cases depend on these protocols only; they never import a provider SDK.
Each port is defined by what it can do (chat, embed, speak), not by vendor.
"""

from __future__ import annotations

from collections.abc import AsyncIterator
from typing import Any, Literal, Protocol, runtime_checkable

from pydantic import BaseModel, ConfigDict, Field

Role = Literal["system", "user", "assistant"]
EmbedKind = Literal["query", "document"]


class ChatMessage(BaseModel):
    model_config = ConfigDict(frozen=True)
    role: Role
    content: str


class Usage(BaseModel):
    input_tokens: int = 0
    output_tokens: int = 0

    @property
    def total(self) -> int:
        return self.input_tokens + self.output_tokens


class ChatRequest(BaseModel):
    """One model call. `metadata` is for telemetry only and never sent to the model."""

    model_config = ConfigDict(frozen=True)
    system: str = ""
    messages: tuple[ChatMessage, ...]
    response_schema: dict[str, Any] | None = None
    max_output_tokens: int = 512
    temperature: float = 0.1
    timeout_s: float = 30.0
    stop: tuple[str, ...] = ()
    # Reasoning models (Meta Muse): effort and the extra token budget spent
    # thinking before the visible answer. Ignored by non-reasoning providers.
    reasoning_effort: str | None = None
    reasoning_budget: int | None = None
    metadata: dict[str, str] = Field(default_factory=dict)


class ChatResult(BaseModel):
    text: str
    parsed: dict[str, Any] | None = None
    usage: Usage = Field(default_factory=Usage)
    finish_reason: str = "stop"
    latency_ms: int = 0
    provider: str = ""
    model_id: str = ""


class ChatDelta(BaseModel):
    """A streamed piece. The final delta has `done=True` and carries usage."""

    text: str = ""
    done: bool = False
    usage: Usage | None = None
    finish_reason: str | None = None


class ChatCapabilities(BaseModel):
    model_config = ConfigDict(frozen=True)
    streaming: bool = True
    json_schema: bool = False
    tool_calls: bool = False
    vision: bool = False
    max_context_tokens: int = 8192


class VoiceInfo(BaseModel):
    id: str
    language: str
    gender: str = ""


class AudioChunk(BaseModel):
    audio: bytes
    mime: str = "audio/wav"
    duration_ms: int = 0


@runtime_checkable
class ChatModel(Protocol):
    provider: str
    model_id: str
    capabilities: ChatCapabilities

    async def generate(self, req: ChatRequest) -> ChatResult: ...

    def stream(self, req: ChatRequest) -> AsyncIterator[ChatDelta]: ...


@runtime_checkable
class EmbeddingModel(Protocol):
    provider: str
    model_id: str
    dimensions: int

    async def embed(self, texts: list[str], kind: EmbedKind) -> list[list[float]]: ...


@runtime_checkable
class SpeechSynthesizer(Protocol):
    provider: str
    voices: list[VoiceInfo]

    async def synthesize(self, text: str, voice_id: str, *, rate: float = 1.0) -> AudioChunk: ...
