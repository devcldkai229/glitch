"""Meta Model API adapter (GL-ADR-030/063): OpenAI-compatible chat completions.

Base URL https://api.meta.ai/v1, `Authorization: Bearer <key>`. Chat only:
the API has no embedding endpoint. Muse models reason before they answer and
the reasoning tokens count against `max_completion_tokens`, so the adapter
adds `reasoning_budget` on top of the profile's visible output budget and
sends `reasoning_effort`. A response cut off before any visible text
(`content` null, `finish_reason` length) is a retryable error, never an
empty answer. Prompts, outputs and the key are never logged.
"""

from __future__ import annotations

import json
import time
from collections.abc import AsyncIterator
from typing import Any

import httpx

from glitch_ai.providers.errors import (
    ProviderBadResponse,
    ProviderConfigError,
    ProviderError,
    ProviderRateLimited,
    ProviderTimeout,
    ProviderUnavailable,
)
from glitch_ai.providers.ports import (
    ChatCapabilities,
    ChatDelta,
    ChatRequest,
    ChatResult,
    Usage,
)

DEFAULT_BASE_URL = "https://api.meta.ai/v1"


class ProviderAuthError(ProviderError):
    """401/403: the key is wrong or revoked. Falls through to the next model."""

    retryable = True


class ProviderTruncated(ProviderError):
    """The model spent its whole budget reasoning and produced no answer."""

    retryable = True


def _raise_for(resp: httpx.Response) -> None:
    code = resp.status_code
    if code == 429:
        err = ProviderRateLimited("meta: rate limited")
        err.retry_after = resp.headers.get("retry-after")  # type: ignore[attr-defined]
        raise err
    if code in (401, 403):
        raise ProviderAuthError(f"meta: http {code}")
    if code == 504 or code >= 500:
        raise ProviderUnavailable(f"meta: http {code}")
    if code >= 400:
        # 400 = invalid request or context overflow; never echo the body.
        raise ProviderBadResponse(f"meta: http {code}")


def strict_schema(schema: Any) -> Any:
    """Meta's strict JSON schema mode wants every object closed
    (`additionalProperties: false`) with every property listed in `required`.
    Returns a copy; the caller's schema is never mutated."""
    if isinstance(schema, list):
        return [strict_schema(x) for x in schema]
    if not isinstance(schema, dict):
        return schema
    out = {k: strict_schema(v) for k, v in schema.items()}
    if out.get("type") == "object" or "properties" in out:
        props = out.get("properties") or {}
        out["additionalProperties"] = False
        out["required"] = list(props)
    return out


def _usage(data: dict[str, Any] | None) -> Usage:
    u = data or {}
    return Usage(input_tokens=int(u.get("prompt_tokens") or 0), output_tokens=int(u.get("completion_tokens") or 0))


class MetaClient:
    """Shared transport. Create once per process and close on shutdown."""

    def __init__(self, api_key: str, base_url: str = DEFAULT_BASE_URL, *, max_connections: int = 16) -> None:
        if not api_key:
            raise ProviderConfigError("META_API_KEY is empty")
        self.base_url = base_url.rstrip("/")
        self._http = httpx.AsyncClient(
            base_url=self.base_url,
            headers={"Authorization": f"Bearer {api_key}"},
            timeout=httpx.Timeout(60.0, connect=5.0),
            limits=httpx.Limits(max_connections=max_connections, max_keepalive_connections=max_connections),
        )
        self._ping_at = 0.0
        self._ping_ok = False

    @property
    def http(self) -> httpx.AsyncClient:
        return self._http

    async def aclose(self) -> None:
        await self._http.aclose()

    async def ping(self, *, ttl_s: float = 60.0) -> bool:
        """GET /models, cached: readiness must not spend a request per probe."""
        now = time.monotonic()
        if now - self._ping_at < ttl_s:
            return self._ping_ok
        try:
            r = await self._http.get("/models", timeout=5.0)
            self._ping_ok = r.status_code == 200
        except httpx.HTTPError:
            self._ping_ok = False
        self._ping_at = now
        return self._ping_ok


class MetaChat:
    provider = "meta"

    def __init__(
        self,
        client: MetaClient,
        model_id: str,
        *,
        reasoning_effort: str = "minimal",
        reasoning_budget: int = 1024,
        max_context_tokens: int = 1_048_576,
    ) -> None:
        self.model_id = model_id
        self._client = client
        self._effort = reasoning_effort
        self._budget = reasoning_budget
        self.capabilities = ChatCapabilities(streaming=True, json_schema=True, max_context_tokens=max_context_tokens)

    def _body(self, req: ChatRequest, stream: bool) -> dict[str, Any]:
        messages: list[dict[str, str]] = []
        if req.system:
            messages.append({"role": "system", "content": req.system})
        messages.extend({"role": m.role, "content": m.content} for m in req.messages)
        effort = req.reasoning_effort or self._effort
        budget = req.reasoning_budget if req.reasoning_budget is not None else self._budget
        body: dict[str, Any] = {
            "model": self.model_id,
            "messages": messages,
            "max_completion_tokens": req.max_output_tokens + budget,
            "reasoning_effort": effort,
            "stream": stream,
        }
        if req.response_schema is not None:
            body["response_format"] = {
                "type": "json_schema",
                "json_schema": {"name": "output", "schema": strict_schema(req.response_schema), "strict": True},
            }
        return body

    async def generate(self, req: ChatRequest) -> ChatResult:
        started = time.perf_counter()
        try:
            resp = await self._client.http.post("/chat/completions", json=self._body(req, False), timeout=req.timeout_s)
        except httpx.TimeoutException as e:
            raise ProviderTimeout("meta: timeout") from e
        except httpx.HTTPError as e:
            raise ProviderUnavailable("meta: transport error") from e
        _raise_for(resp)
        try:
            data = resp.json()
            choice = data["choices"][0]
            content = choice["message"].get("content")
            finish = str(choice.get("finish_reason") or "stop")
        except (ValueError, KeyError, TypeError, IndexError) as e:
            raise ProviderBadResponse("meta: malformed chat response") from e
        if not content:
            if finish == "length":
                raise ProviderTruncated("meta: reasoning used the whole budget")
            raise ProviderBadResponse("meta: empty answer")
        text = str(content)
        parsed: dict[str, Any] | None = None
        if req.response_schema is not None:
            try:
                obj = json.loads(text)
            except ValueError as e:
                raise ProviderBadResponse("meta: output is not JSON") from e
            if not isinstance(obj, dict):
                raise ProviderBadResponse("meta: output is not a JSON object")
            parsed = obj
        return ChatResult(
            text=text,
            parsed=parsed,
            usage=_usage(data.get("usage")),
            finish_reason=finish,
            latency_ms=int((time.perf_counter() - started) * 1000),
            provider=self.provider,
            model_id=self.model_id,
        )

    async def stream(self, req: ChatRequest) -> AsyncIterator[ChatDelta]:
        usage: Usage | None = None
        finish: str | None = None
        produced = False
        try:
            async with self._client.http.stream(
                "POST",
                "/chat/completions",
                json=self._body(req, True) | {"stream_options": {"include_usage": True}},
                headers={"Accept": "text/event-stream"},
                timeout=req.timeout_s,
            ) as resp:
                _raise_for(resp)
                async for line in resp.aiter_lines():
                    if not line.startswith("data:"):
                        continue
                    payload = line[5:].strip()
                    if payload == "[DONE]":
                        break
                    try:
                        data = json.loads(payload)
                    except ValueError as e:
                        raise ProviderBadResponse("meta: malformed stream line") from e
                    if data.get("error"):
                        raise ProviderUnavailable("meta: stream error")
                    if data.get("usage"):
                        usage = _usage(data["usage"])
                    for choice in data.get("choices") or []:
                        piece = (choice.get("delta") or {}).get("content") or ""
                        if piece:
                            produced = True
                            yield ChatDelta(text=str(piece))
                        if choice.get("finish_reason"):
                            finish = str(choice["finish_reason"])
        except httpx.TimeoutException as e:
            raise ProviderTimeout("meta: timeout") from e
        except httpx.HTTPError as e:
            raise ProviderUnavailable("meta: transport error") from e
        if not produced and finish == "length":
            raise ProviderTruncated("meta: reasoning used the whole budget")
        yield ChatDelta(done=True, usage=usage or Usage(), finish_reason=finish or "stop")
