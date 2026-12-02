"""Ollama adapter (dev default, GL-ADR-030): /api/chat and /api/embed.

One shared httpx.AsyncClient per base URL keeps connections warm. Errors are
mapped to the provider taxonomy so the registry can fall back or shed load.
"""

from __future__ import annotations

import json
import time
from collections.abc import AsyncIterator
from typing import Any

import httpx

from glitch_ai.providers.errors import (
    ProviderBadResponse,
    ProviderRateLimited,
    ProviderTimeout,
    ProviderUnavailable,
)
from glitch_ai.providers.ports import (
    ChatCapabilities,
    ChatDelta,
    ChatRequest,
    ChatResult,
    EmbedKind,
    Usage,
)


def _raise_for(resp: httpx.Response) -> None:
    if resp.status_code == 429:
        raise ProviderRateLimited("ollama: rate limited")
    if resp.status_code >= 500:
        raise ProviderUnavailable(f"ollama: http {resp.status_code}")
    if resp.status_code >= 400:
        # 404 = model not pulled; never echo the body (may contain prompt text).
        raise ProviderBadResponse(f"ollama: http {resp.status_code}")


class OllamaClient:
    """Thin shared transport. Create once per process and close on shutdown."""

    def __init__(self, base_url: str, *, max_connections: int = 16) -> None:
        self.base_url = base_url.rstrip("/")
        self._http = httpx.AsyncClient(
            base_url=self.base_url,
            timeout=httpx.Timeout(60.0, connect=3.0),
            limits=httpx.Limits(max_connections=max_connections, max_keepalive_connections=max_connections),
        )

    async def aclose(self) -> None:
        await self._http.aclose()

    @property
    def http(self) -> httpx.AsyncClient:
        return self._http

    async def ping(self) -> bool:
        try:
            r = await self._http.get("/api/version", timeout=2.0)
        except httpx.HTTPError:
            return False
        return r.status_code == 200


class OllamaChat:
    provider = "ollama"

    def __init__(self, client: OllamaClient, model_id: str, *, num_ctx: int = 4096, keep_alive: str = "30m") -> None:
        self.model_id = model_id
        self._client = client
        self._num_ctx = num_ctx
        self._keep_alive = keep_alive
        self.capabilities = ChatCapabilities(streaming=True, json_schema=True, max_context_tokens=num_ctx)

    def _body(self, req: ChatRequest, stream: bool) -> dict[str, Any]:
        messages: list[dict[str, str]] = []
        if req.system:
            messages.append({"role": "system", "content": req.system})
        messages.extend({"role": m.role, "content": m.content} for m in req.messages)
        options: dict[str, Any] = {
            "temperature": req.temperature,
            "num_predict": req.max_output_tokens,
            "num_ctx": self._num_ctx,
        }
        if req.stop:
            options["stop"] = list(req.stop)
        body: dict[str, Any] = {
            "model": self.model_id,
            "messages": messages,
            "stream": stream,
            "options": options,
            "keep_alive": self._keep_alive,
        }
        if req.response_schema is not None:
            body["format"] = req.response_schema
        return body

    async def generate(self, req: ChatRequest) -> ChatResult:
        started = time.perf_counter()
        try:
            resp = await self._client.http.post("/api/chat", json=self._body(req, False), timeout=req.timeout_s)
        except httpx.TimeoutException as e:
            raise ProviderTimeout("ollama: timeout") from e
        except httpx.HTTPError as e:
            raise ProviderUnavailable("ollama: transport error") from e
        _raise_for(resp)
        try:
            data = resp.json()
            text = str(data["message"]["content"])
        except (ValueError, KeyError, TypeError) as e:
            raise ProviderBadResponse("ollama: malformed chat response") from e
        parsed: dict[str, Any] | None = None
        if req.response_schema is not None:
            try:
                obj = json.loads(text)
            except ValueError as e:
                raise ProviderBadResponse("ollama: output is not JSON") from e
            if not isinstance(obj, dict):
                raise ProviderBadResponse("ollama: output is not a JSON object")
            parsed = obj
        return ChatResult(
            text=text,
            parsed=parsed,
            usage=Usage(
                input_tokens=int(data.get("prompt_eval_count", 0)), output_tokens=int(data.get("eval_count", 0))
            ),
            finish_reason=str(data.get("done_reason") or "stop"),
            latency_ms=int((time.perf_counter() - started) * 1000),
            provider=self.provider,
            model_id=self.model_id,
        )

    async def stream(self, req: ChatRequest) -> AsyncIterator[ChatDelta]:
        try:
            async with self._client.http.stream(
                "POST", "/api/chat", json=self._body(req, True), timeout=req.timeout_s
            ) as resp:
                _raise_for(resp)
                async for line in resp.aiter_lines():
                    if not line.strip():
                        continue
                    try:
                        data = json.loads(line)
                    except ValueError as e:
                        raise ProviderBadResponse("ollama: malformed stream line") from e
                    if data.get("error"):
                        raise ProviderUnavailable("ollama: stream error")
                    piece = str((data.get("message") or {}).get("content") or "")
                    if data.get("done"):
                        yield ChatDelta(
                            text=piece,
                            done=True,
                            usage=Usage(
                                input_tokens=int(data.get("prompt_eval_count", 0)),
                                output_tokens=int(data.get("eval_count", 0)),
                            ),
                            finish_reason=str(data.get("done_reason") or "stop"),
                        )
                        return
                    if piece:
                        yield ChatDelta(text=piece)
        except httpx.TimeoutException as e:
            raise ProviderTimeout("ollama: timeout") from e
        except httpx.HTTPError as e:
            raise ProviderUnavailable("ollama: transport error") from e


class OllamaEmbedding:
    provider = "ollama"

    def __init__(self, client: OllamaClient, model_id: str, dimensions: int, *, timeout_s: float = 30.0) -> None:
        self.model_id = model_id
        self.dimensions = dimensions
        self._client = client
        self._timeout = timeout_s

    async def embed(self, texts: list[str], kind: EmbedKind) -> list[list[float]]:
        # bge-m3 needs no query/document prefix; `kind` is kept for models that do.
        del kind
        if not texts:
            return []
        try:
            resp = await self._client.http.post(
                "/api/embed", json={"model": self.model_id, "input": texts, "truncate": True}, timeout=self._timeout
            )
        except httpx.TimeoutException as e:
            raise ProviderTimeout("ollama: embed timeout") from e
        except httpx.HTTPError as e:
            raise ProviderUnavailable("ollama: transport error") from e
        _raise_for(resp)
        try:
            vectors = [[float(x) for x in v] for v in resp.json()["embeddings"]]
        except (ValueError, KeyError, TypeError) as e:
            raise ProviderBadResponse("ollama: malformed embed response") from e
        if len(vectors) != len(texts) or any(len(v) != self.dimensions for v in vectors):
            raise ProviderBadResponse("ollama: embedding count or dimensions mismatch")
        return vectors
