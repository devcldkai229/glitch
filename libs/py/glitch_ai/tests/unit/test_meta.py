"""Meta Model API adapter: request shape, error mapping, truncation, fallback."""

from __future__ import annotations

import json

import httpx
import pytest
import respx

from glitch_ai.providers.errors import (
    ProviderBadResponse,
    ProviderConfigError,
    ProviderRateLimited,
    ProviderUnavailable,
)
from glitch_ai.providers.meta import MetaChat, MetaClient, ProviderAuthError, ProviderTruncated
from glitch_ai.providers.ports import ChatMessage, ChatRequest
from glitch_ai.providers.registry import ProviderRegistry, RegistryConfig

BASE = "https://meta.test/v1"


def _req(**kw: object) -> ChatRequest:
    return ChatRequest(system="sys", messages=(ChatMessage(role="user", content="hi"),), max_output_tokens=100, **kw)  # type: ignore[arg-type]


def _ok(content: str | None, finish: str = "stop") -> httpx.Response:
    return httpx.Response(
        200,
        json={
            "choices": [{"message": {"role": "assistant", "content": content}, "finish_reason": finish}],
            "usage": {
                "prompt_tokens": 12,
                "completion_tokens": 40,
                "completion_tokens_details": {"reasoning_tokens": 30},
            },
        },
    )


@respx.mock
async def test_generate_sends_reasoning_budget_and_parses() -> None:
    route = respx.post(f"{BASE}/chat/completions").mock(return_value=_ok("xin chào"))
    chat = MetaChat(MetaClient("k", BASE), "muse-spark-1.3", reasoning_effort="minimal", reasoning_budget=500)
    res = await chat.generate(_req())
    assert res.text == "xin chào" and res.provider == "meta"
    assert res.usage.input_tokens == 12 and res.usage.output_tokens == 40
    body = json.loads(route.calls[0].request.content)
    assert body["max_completion_tokens"] == 600
    assert body["reasoning_effort"] == "minimal"
    assert body["messages"][0] == {"role": "system", "content": "sys"}
    assert route.calls[0].request.headers["authorization"] == "Bearer k"


@respx.mock
async def test_request_overrides_effort_and_schema() -> None:
    route = respx.post(f"{BASE}/chat/completions").mock(return_value=_ok('{"a": 1}'))
    chat = MetaChat(MetaClient("k", BASE), "m")
    schema = {
        "type": "object",
        "properties": {"a": {"type": "integer"}, "b": {"type": "object", "properties": {"c": {"type": "string"}}}},
        "required": ["a"],
    }
    res = await chat.generate(_req(reasoning_effort="low", reasoning_budget=0, response_schema=schema))
    assert res.parsed == {"a": 1}
    body = json.loads(route.calls[0].request.content)
    assert body["reasoning_effort"] == "low" and body["max_completion_tokens"] == 100
    sent = body["response_format"]["json_schema"]["schema"]
    assert sent["additionalProperties"] is False and sent["required"] == ["a", "b"]
    assert sent["properties"]["b"]["additionalProperties"] is False
    assert "additionalProperties" not in schema  # caller's schema untouched


@respx.mock
async def test_truncated_reasoning_is_retryable() -> None:
    respx.post(f"{BASE}/chat/completions").mock(return_value=_ok(None, "length"))
    with pytest.raises(ProviderTruncated) as e:
        await MetaChat(MetaClient("k", BASE), "m").generate(_req())
    assert e.value.retryable


@pytest.mark.parametrize(
    ("status", "exc"),
    [
        (429, ProviderRateLimited),
        (401, ProviderAuthError),
        (503, ProviderUnavailable),
        (504, ProviderUnavailable),
        (400, ProviderBadResponse),
    ],
)
@respx.mock
async def test_error_mapping(status: int, exc: type[Exception]) -> None:
    respx.post(f"{BASE}/chat/completions").mock(return_value=httpx.Response(status, json={"error": "secret prompt"}))
    with pytest.raises(exc) as e:
        await MetaChat(MetaClient("k", BASE), "m").generate(_req())
    assert "secret prompt" not in str(e.value)


@respx.mock
async def test_stream_yields_text_then_usage() -> None:
    sse = "\n".join(
        [
            'data: {"choices":[{"delta":{"content":"Hel"}}]}',
            'data: {"choices":[{"delta":{"content":"lo"},"finish_reason":"stop"}]}',
            'data: {"choices":[],"usage":{"prompt_tokens":3,"completion_tokens":5}}',
            "data: [DONE]",
            "",
        ]
    )
    respx.post(f"{BASE}/chat/completions").mock(
        return_value=httpx.Response(200, text=sse, headers={"content-type": "text/event-stream"})
    )
    deltas = [d async for d in MetaChat(MetaClient("k", BASE), "m").stream(_req())]
    assert "".join(d.text for d in deltas) == "Hello"
    assert deltas[-1].done and deltas[-1].usage is not None and deltas[-1].usage.output_tokens == 5


def test_empty_key_refused() -> None:
    with pytest.raises(ProviderConfigError):
        MetaClient("", BASE)


def _meta_cfg() -> RegistryConfig:
    return RegistryConfig.from_mapping(
        {
            "providers": {"meta": {"base_url": BASE}},
            "profiles": {
                "t": {"chain": ["meta:muse-spark-1.3", "fake:local"], "max_out": 50, "reasoning_effort": "low"}
            },
        }
    )


def test_registry_meta_needs_opt_in_and_key(monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.delenv("META_API_KEY", raising=False)
    with pytest.raises(ProviderConfigError):
        ProviderRegistry(_meta_cfg(), allow_paid=False)
    with pytest.raises(ProviderConfigError):
        ProviderRegistry(_meta_cfg(), allow_paid=True)


@respx.mock
async def test_registry_falls_back_to_local_when_meta_down(monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.setenv("META_API_KEY", "k")
    monkeypatch.delenv("META_BASE_URL", raising=False)
    route = respx.post(f"{BASE}/chat/completions").mock(return_value=httpx.Response(503))
    reg = ProviderRegistry(_meta_cfg(), allow_paid=True)
    chat = reg.chat("t")
    res = await chat.generate(chat.request([ChatMessage(role="user", content="hi")]))
    assert res.provider == "fake"
    assert json.loads(route.calls[0].request.content)["reasoning_effort"] == "low"
    await reg.aclose()
