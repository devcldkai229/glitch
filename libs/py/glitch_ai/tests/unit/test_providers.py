from __future__ import annotations

import asyncio
import json

import httpx
import pytest
import respx

from glitch_ai.providers.errors import (
    CircuitOpen,
    ProviderBadResponse,
    ProviderBusy,
    ProviderConfigError,
    ProviderUnavailable,
)
from glitch_ai.providers.fake import FakeChat
from glitch_ai.providers.ollama import OllamaChat, OllamaClient, OllamaEmbedding
from glitch_ai.providers.ports import ChatMessage, ChatRequest
from glitch_ai.providers.registry import ProviderRegistry, RegistryConfig
from glitch_ai.providers.resilience import CircuitBreaker, ConcurrencyGate


def _cfg(**extra: object) -> RegistryConfig:
    raw = {
        "providers": {"fake": {"max_concurrency": 1, "queue_wait_s": 0.05}},
        "profiles": {
            "t.answer": {"chain": ["fake:primary", "fake:backup"], "max_out": 100, "timeout_s": 1},
            "t.single": {"chain": ["fake:only"], "timeout_s": 0.2},
        },
        "embeddings": {"messages": {"model": "fake:emb", "dimensions": 16}},
    }
    raw.update(extra)
    return RegistryConfig.from_mapping(raw)


def _req(chat: object) -> ChatRequest:
    return chat.request([ChatMessage(role="user", content="hi")], system="s")  # type: ignore[attr-defined, no-any-return]


async def test_fallback_to_backup_when_primary_fails() -> None:
    reg = ProviderRegistry(_cfg(), allow_paid=False)
    chat = reg.chat("t.answer")
    primary = reg.fake("fake:primary")
    assert isinstance(primary, FakeChat)
    primary.fail_with = ProviderUnavailable("down")
    res = await chat.generate(_req(chat))
    assert res.model_id == "backup"
    assert res.text == "fake answer"


async def test_stream_falls_back_only_before_first_token() -> None:
    reg = ProviderRegistry(_cfg(), allow_paid=False)
    chat = reg.chat("t.answer")
    primary = reg.fake("fake:primary")
    assert isinstance(primary, FakeChat)
    primary.fail_with = ProviderUnavailable("down")
    text = "".join([d.text async for d in chat.stream(_req(chat))])
    assert text == "fake answer"


async def test_non_retryable_error_is_raised() -> None:
    reg = ProviderRegistry(_cfg(), allow_paid=False)
    chat = reg.chat("t.answer")
    primary = reg.fake("fake:primary")
    assert isinstance(primary, FakeChat)
    primary.fail_with = ProviderBadResponse("bad")
    with pytest.raises(ProviderBadResponse):
        await chat.generate(_req(chat))


async def test_gate_sheds_load_when_busy() -> None:
    gate = ConcurrencyGate(limit=1, wait_s=0.01)
    async with gate.slot():
        with pytest.raises(ProviderBusy):
            async with gate.slot():
                pass
    async with gate.slot():
        assert gate.in_flight == 1


async def test_single_lane_times_out_then_retries_once() -> None:
    reg = ProviderRegistry(_cfg(), allow_paid=False)
    chat = reg.chat("t.single")
    only = reg.fake("fake:only")
    assert isinstance(only, FakeChat)

    calls = 0

    async def slow(req: ChatRequest) -> object:
        nonlocal calls
        calls += 1
        await asyncio.sleep(1)
        raise AssertionError("unreachable")

    only.generate = slow  # type: ignore[method-assign, assignment]
    with pytest.raises(Exception):  # noqa: B017 - ProviderTimeout after one retry
        await chat.generate(_req(chat))
    assert calls == 2


def test_breaker_opens_and_half_opens() -> None:
    now = [0.0]
    b = CircuitBreaker(threshold=2, window_s=30, cooldown_s=10, clock=lambda: now[0])
    b.record_failure()
    b.record_failure()
    with pytest.raises(CircuitOpen):
        b.before_call()
    now[0] = 11
    b.before_call()  # trial allowed
    with pytest.raises(CircuitOpen):
        b.before_call()  # only one trial at a time
    b.record_success()
    assert b.state == "closed"


def test_paid_and_meta_embedding_fail_fast() -> None:
    with pytest.raises(ProviderConfigError):
        ProviderRegistry(_cfg(profiles={"x": {"chain": ["bedrock:claude"]}}), allow_paid=False)
    with pytest.raises(ProviderConfigError):
        RegistryConfig.from_mapping({"embeddings": {"m": {"model": "meta:llama", "dimensions": 8}}})
    with pytest.raises(ProviderConfigError):
        RegistryConfig.from_mapping({"profiles": {"x": {"chain": ["nope:model"]}}})


async def test_embedder_batches() -> None:
    reg = ProviderRegistry(_cfg(), allow_paid=False)
    emb = reg.embedder("messages")
    vecs = await emb.embed([f"text {i}" for i in range(70)], "document")
    assert len(vecs) == 70 and all(len(v) == 16 for v in vecs)


@respx.mock
async def test_ollama_chat_stream_and_embed() -> None:
    lines = [
        {"message": {"content": "Xin "}, "done": False},
        {"message": {"content": "chào"}, "done": False},
        {"message": {"content": ""}, "done": True, "prompt_eval_count": 12, "eval_count": 3, "done_reason": "stop"},
    ]
    route = respx.post("http://ollama.test/api/chat").mock(
        return_value=httpx.Response(200, text="\n".join(json.dumps(x) for x in lines))
    )
    respx.post("http://ollama.test/api/embed").mock(
        return_value=httpx.Response(200, json={"embeddings": [[0.1, 0.2], [0.3, 0.4]]})
    )
    client = OllamaClient("http://ollama.test")
    chat = OllamaChat(client, "qwen")
    req = ChatRequest(messages=(ChatMessage(role="user", content="hi"),), system="sys", max_output_tokens=50)
    deltas = [d async for d in chat.stream(req)]
    assert "".join(d.text for d in deltas) == "Xin chào"
    assert deltas[-1].done and deltas[-1].usage is not None and deltas[-1].usage.input_tokens == 12
    body = json.loads(route.calls[0].request.content)
    assert body["options"]["num_predict"] == 50 and body["messages"][0]["role"] == "system"

    emb = OllamaEmbedding(client, "bge-m3", dimensions=2)
    assert await emb.embed(["a", "b"], "document") == [[0.1, 0.2], [0.3, 0.4]]
    bad = OllamaEmbedding(client, "bge-m3", dimensions=3)
    with pytest.raises(ProviderBadResponse):
        await bad.embed(["a", "b"], "document")
    await client.aclose()


@respx.mock
async def test_ollama_maps_http_errors() -> None:
    respx.post("http://ollama.test/api/chat").mock(return_value=httpx.Response(503))
    client = OllamaClient("http://ollama.test")
    chat = OllamaChat(client, "qwen")
    with pytest.raises(ProviderUnavailable):
        await chat.generate(ChatRequest(messages=(ChatMessage(role="user", content="x"),)))
    await client.aclose()
