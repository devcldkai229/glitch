"""Deterministic fake providers for unit/integration tests and CI (no model calls)."""

from __future__ import annotations

import hashlib
import json
import math
from collections.abc import AsyncIterator, Callable
from typing import ClassVar

from glitch_ai.providers.errors import ProviderError
from glitch_ai.providers.ports import (
    AudioChunk,
    ChatCapabilities,
    ChatDelta,
    ChatRequest,
    ChatResult,
    EmbedKind,
    Usage,
    VoiceInfo,
)
from glitch_ai.tokens import estimate_tokens

Responder = Callable[[ChatRequest], str]


def _default_responder(req: ChatRequest) -> str:
    if req.response_schema is not None:
        return json.dumps({"ok": True})
    return "fake answer"


class FakeChat:
    """Answers with `responder(req)`; can be told to fail to exercise fallbacks."""

    provider = "fake"

    def __init__(
        self,
        model_id: str = "fake-chat",
        responder: Responder | None = None,
        *,
        fail_with: ProviderError | None = None,
        chunk_size: int = 8,
    ) -> None:
        self.model_id = model_id
        self.capabilities = ChatCapabilities(streaming=True, json_schema=True, max_context_tokens=32768)
        self.responder = responder or _default_responder
        self.fail_with = fail_with
        self.chunk_size = chunk_size
        self.calls: list[ChatRequest] = []

    def _usage(self, req: ChatRequest, text: str) -> Usage:
        prompt = req.system + "".join(m.content for m in req.messages)
        return Usage(input_tokens=estimate_tokens(prompt), output_tokens=estimate_tokens(text))

    async def generate(self, req: ChatRequest) -> ChatResult:
        self.calls.append(req)
        if self.fail_with is not None:
            raise self.fail_with
        text = self.responder(req)
        parsed = json.loads(text) if req.response_schema is not None else None
        return ChatResult(
            text=text, parsed=parsed, usage=self._usage(req, text), provider=self.provider, model_id=self.model_id
        )

    async def stream(self, req: ChatRequest) -> AsyncIterator[ChatDelta]:
        self.calls.append(req)
        if self.fail_with is not None:
            raise self.fail_with
        text = self.responder(req)
        for i in range(0, len(text), self.chunk_size):
            yield ChatDelta(text=text[i : i + self.chunk_size])
        yield ChatDelta(done=True, usage=self._usage(req, text), finish_reason="stop")


class FakeEmbedding:
    """Stable unit vectors from token hashes: texts sharing words are close (cosine)."""

    provider = "fake"

    def __init__(self, model_id: str = "fake-embed", dimensions: int = 64) -> None:
        self.model_id = model_id
        self.dimensions = dimensions
        self.calls = 0

    def vector(self, text: str) -> list[float]:
        v = [0.0] * self.dimensions
        for word in text.lower().split():
            h = hashlib.sha256(word.encode()).digest()
            v[int.from_bytes(h[:4], "big") % self.dimensions] += 1.0
        norm = math.sqrt(sum(x * x for x in v)) or 1.0
        return [x / norm for x in v]

    async def embed(self, texts: list[str], kind: EmbedKind) -> list[list[float]]:
        del kind
        self.calls += 1
        return [self.vector(t) for t in texts]


class FakeSpeech:
    provider = "fake"
    voices: ClassVar[list[VoiceInfo]] = [
        VoiceInfo(id="host_a", language="vi_VN"),
        VoiceInfo(id="host_b", language="en_US"),
    ]

    async def synthesize(self, text: str, voice_id: str, *, rate: float = 1.0) -> AudioChunk:
        del voice_id
        return AudioChunk(audio=b"RIFF" + text.encode()[:16], duration_ms=int(len(text) * 60 / rate))
