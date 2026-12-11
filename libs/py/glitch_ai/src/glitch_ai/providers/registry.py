"""ProviderRegistry: task profile → resilient model (GL-ADR-030).

Profiles live in YAML (config/ai-profiles.yaml per service):

    providers:
      ollama: { base_url: http://127.0.0.1:11434, max_concurrency: 2, queue_wait_s: 2 }
    profiles:
      search.ask.answer: { chain: [ollama:qwen2.5:7b-instruct], max_out: 600, timeout_s: 20, temperature: 0.1 }
    embeddings:
      messages: { model: ollama:bge-m3, dimensions: 1024 }

Use cases ask `registry.chat("search.ask.answer")` and get a ChatModel that
already applies timeout, one retry before the first token, a circuit breaker,
a concurrency gate, fallback along the chain, and metrics. They never import
a provider SDK.
"""

from __future__ import annotations

import asyncio
import os
import time
from collections.abc import AsyncIterator, Mapping
from dataclasses import dataclass, field
from pathlib import Path
from typing import Any

import yaml

from glitch_ai.opsflags import ops_flags
from glitch_ai.providers.errors import (
    CircuitOpen,
    ProviderBusy,
    ProviderConfigError,
    ProviderError,
    ProviderRateLimited,
    ProviderTimeout,
    ProviderUnavailable,
)
from glitch_ai.providers.fake import FakeChat, FakeEmbedding
from glitch_ai.providers.meta import DEFAULT_BASE_URL as META_BASE_URL
from glitch_ai.providers.meta import MetaChat, MetaClient
from glitch_ai.providers.ollama import OllamaChat, OllamaClient, OllamaEmbedding
from glitch_ai.providers.ports import (
    ChatCapabilities,
    ChatDelta,
    ChatMessage,
    ChatModel,
    ChatRequest,
    ChatResult,
    EmbeddingModel,
    EmbedKind,
)
from glitch_ai.providers.resilience import CircuitBreaker, ConcurrencyGate
from glitch_ai.telemetry import metrics
from glitch_ai.tracing import end_model_span, start_model_span

PAID_PROVIDERS = frozenset({"bedrock", "meta"})
KNOWN_PROVIDERS = frozenset({"ollama", "fake", *PAID_PROVIDERS})
# Errors after which the same model is retried once (before any token).
_RETRY_SAME = (ProviderTimeout,)


@dataclass(frozen=True)
class ChatProfile:
    name: str
    chain: tuple[str, ...]
    max_out: int = 512
    timeout_s: float = 30.0
    temperature: float = 0.1
    reasoning_effort: str | None = None
    reasoning_budget: int | None = None


@dataclass(frozen=True)
class EmbeddingProfile:
    name: str
    model: str
    dimensions: int


@dataclass
class _Lane:
    """One (provider, model) with its own breaker and the provider's gate."""

    model: ChatModel
    breaker: CircuitBreaker
    gate: ConcurrencyGate

    @property
    def label(self) -> str:
        return f"{self.model.provider}:{self.model.model_id}"


def split_ref(ref: str) -> tuple[str, str]:
    provider, sep, model = ref.partition(":")
    if not sep or not model:
        raise ProviderConfigError(f"model ref must be provider:model, got {ref!r}")
    if provider not in KNOWN_PROVIDERS:
        raise ProviderConfigError(f"unknown provider {provider!r}")
    return provider, model


class ResilientChat:
    """A ChatModel over a fallback chain of lanes."""

    def __init__(self, profile: ChatProfile, lanes: list[_Lane]) -> None:
        if not lanes:
            raise ProviderConfigError(f"profile {profile.name} has an empty chain")
        self.profile = profile
        self._lanes = lanes
        first = lanes[0].model
        self.provider = first.provider
        self.model_id = first.model_id
        self.capabilities: ChatCapabilities = first.capabilities

    def request(
        self,
        messages: list[ChatMessage] | tuple[ChatMessage, ...],
        *,
        system: str = "",
        response_schema: dict[str, Any] | None = None,
        metadata: Mapping[str, str] | None = None,
    ) -> ChatRequest:
        """Build a request with this profile's limits."""
        return ChatRequest(
            system=system,
            messages=tuple(messages),
            response_schema=response_schema,
            max_output_tokens=self.profile.max_out,
            temperature=self.profile.temperature,
            timeout_s=self.profile.timeout_s,
            reasoning_effort=self.profile.reasoning_effort,
            reasoning_budget=self.profile.reasoning_budget,
            metadata=dict(metadata or {}),
        )

    def _attempts(self) -> list[tuple[_Lane, bool]]:
        """(lane, is_retry) in order: every lane once, the last lane retried once on timeout."""
        lanes = self._allowed()
        out = [(lane, False) for lane in lanes]
        out.append((lanes[-1], True))
        return out

    def _allowed(self) -> list[_Lane]:
        """The chain under the operators' switches and routing policy."""
        if ops_flags.stopped(self.profile.name.split(".")[0]):
            raise ProviderUnavailable("stopped by an operator")
        lanes = [x for x in self._lanes if not ops_flags.provider_off(x.model.provider)]
        if ops_flags.routing == "local_only":
            lanes = [x for x in lanes if x.model.provider not in PAID_PROVIDERS]
        elif ops_flags.routing == "local_first":
            lanes.sort(key=lambda x: x.model.provider in PAID_PROVIDERS)
        if not lanes:
            raise ProviderUnavailable("no model is allowed by the operators")
        return lanes

    async def generate(self, req: ChatRequest) -> ChatResult:
        await ops_flags.ensure()
        last: ProviderError | None = None
        for lane, is_retry in self._attempts():
            if is_retry and not isinstance(last, _RETRY_SAME):
                break
            try:
                lane.breaker.before_call()
            except CircuitOpen as e:
                last = e
                continue
            started = time.perf_counter()
            span = self._span(req, lane, is_retry)
            try:
                async with lane.gate.slot():
                    result = await asyncio.wait_for(lane.model.generate(req), timeout=req.timeout_s)
            except TimeoutError:
                lane.breaker.record_failure()
                last = ProviderTimeout("timeout")
                self._observe(req, lane, "timeout", started, span=span)
                continue
            except ProviderBusy as e:
                lane.breaker.release_trial()
                last = e
                self._observe(req, lane, "busy", started, span=span)
                continue
            except ProviderError as e:
                if not isinstance(e, ProviderRateLimited):
                    lane.breaker.record_failure()
                else:
                    lane.breaker.release_trial()
                last = e
                self._observe(req, lane, "error", started, span=span)
                if not e.retryable:
                    raise
                continue
            except BaseException:
                end_model_span(span, "cancelled")
                raise
            lane.breaker.record_success()
            self._observe(
                req,
                lane,
                "ok",
                started,
                tokens_in=result.usage.input_tokens,
                tokens_out=result.usage.output_tokens,
                span=span,
            )
            if lane is not self._lanes[0]:
                metrics.fallback.labels(task=self.profile.name).inc()
            return result
        raise last or ProviderBusy("no lane available")

    async def stream(self, req: ChatRequest) -> AsyncIterator[ChatDelta]:
        """Falls back only before the first delta; afterwards errors propagate."""
        await ops_flags.ensure()
        last: ProviderError | None = None
        for lane, is_retry in self._attempts():
            if is_retry and not isinstance(last, _RETRY_SAME):
                break
            try:
                lane.breaker.before_call()
            except CircuitOpen as e:
                last = e
                continue
            started = time.perf_counter()
            span = self._span(req, lane, is_retry)
            emitted = False
            try:
                async with lane.gate.slot():
                    async with asyncio.timeout(req.timeout_s):
                        async for delta in lane.model.stream(req):
                            emitted = True
                            if delta.done:
                                lane.breaker.record_success()
                                u = delta.usage
                                self._observe(
                                    req,
                                    lane,
                                    "ok",
                                    started,
                                    tokens_in=u.input_tokens if u else 0,
                                    tokens_out=u.output_tokens if u else 0,
                                    span=span,
                                )
                                if lane is not self._lanes[0]:
                                    metrics.fallback.labels(task=self.profile.name).inc()
                            yield delta
                return
            except TimeoutError:
                lane.breaker.record_failure()
                self._observe(req, lane, "timeout", started, span=span)
                if emitted:
                    raise ProviderTimeout("timeout mid-stream") from None
                last = ProviderTimeout("timeout")
                continue
            except ProviderBusy as e:
                lane.breaker.release_trial()
                self._observe(req, lane, "busy", started, span=span)
                last = e
                continue
            except ProviderError as e:
                if isinstance(e, ProviderRateLimited):
                    lane.breaker.release_trial()
                else:
                    lane.breaker.record_failure()
                self._observe(req, lane, "error", started, span=span)
                if emitted or not e.retryable:
                    raise
                last = e
                continue
            except (asyncio.CancelledError, GeneratorExit):
                # Client went away: no verdict on the provider's health.
                lane.breaker.release_trial()
                self._observe(req, lane, "cancelled", started, span=span)
                raise
            finally:
                end_model_span(span, "incomplete")  # no-op once _observe ended it
        raise last or ProviderBusy("no lane available")

    def _task(self, req: ChatRequest) -> str:
        return req.metadata.get("task", self.profile.name)

    def _span(self, req: ChatRequest, lane: _Lane, is_retry: bool) -> Any:
        return start_model_span(
            "chat",
            lane.model.provider,
            lane.model.model_id,
            self._task(req),
            lane_index=self._lanes.index(lane),
            retry=is_retry,
        )

    def _observe(
        self,
        req: ChatRequest,
        lane: _Lane,
        outcome: str,
        started: float,
        *,
        tokens_in: int = 0,
        tokens_out: int = 0,
        span: Any = None,
    ) -> None:
        task = self._task(req)
        if span is not None:
            end_model_span(span, outcome, tokens_in=tokens_in, tokens_out=tokens_out)
        metrics.requests.labels(task=task, provider=lane.model.provider, outcome=outcome).inc()
        metrics.latency.labels(task=task, provider=lane.model.provider).observe(time.perf_counter() - started)
        if tokens_in or tokens_out:
            metrics.tokens.labels(task=task, provider=lane.model.provider, direction="in").inc(tokens_in)
            metrics.tokens.labels(task=task, provider=lane.model.provider, direction="out").inc(tokens_out)


class ResilientEmbedding:
    """An EmbeddingModel behind a breaker, a gate and request batching."""

    def __init__(
        self,
        profile: EmbeddingProfile,
        model: EmbeddingModel,
        breaker: CircuitBreaker,
        gate: ConcurrencyGate,
        *,
        batch_size: int = 32,
    ) -> None:
        self.profile = profile
        self.provider = model.provider
        self.model_id = model.model_id
        self.dimensions = model.dimensions
        self._model = model
        self._breaker = breaker
        self._gate = gate
        self._batch = batch_size

    async def embed(self, texts: list[str], kind: EmbedKind) -> list[list[float]]:
        await ops_flags.ensure()
        if ops_flags.provider_off(self.provider):
            raise ProviderUnavailable("turned off by an operator")
        out: list[list[float]] = []
        for i in range(0, len(texts), self._batch):
            part = texts[i : i + self._batch]
            self._breaker.before_call()
            started = time.perf_counter()
            span = start_model_span("embeddings", self.provider, self.model_id, f"embed.{self.profile.name}")
            span.set_attribute("glitch.ai.batch_size", len(part))
            try:
                async with self._gate.slot():
                    vectors = await self._model.embed(part, kind)
            except ProviderBusy:
                self._breaker.release_trial()
                end_model_span(span, "busy")
                raise
            except BaseException as e:
                end_model_span(span, "error" if isinstance(e, ProviderError) else "cancelled")
                if not isinstance(e, ProviderError):
                    raise
                self._breaker.record_failure()
                metrics.requests.labels(
                    task=f"embed.{self.profile.name}", provider=self.provider, outcome="error"
                ).inc()
                raise
            self._breaker.record_success()
            end_model_span(span, "ok")
            metrics.requests.labels(task=f"embed.{self.profile.name}", provider=self.provider, outcome="ok").inc()
            metrics.latency.labels(task=f"embed.{self.profile.name}", provider=self.provider).observe(
                time.perf_counter() - started
            )
            out.extend(vectors)
        return out


@dataclass
class RegistryConfig:
    providers: dict[str, dict[str, Any]] = field(default_factory=dict)
    profiles: dict[str, ChatProfile] = field(default_factory=dict)
    embeddings: dict[str, EmbeddingProfile] = field(default_factory=dict)

    @classmethod
    def from_mapping(cls, raw: Mapping[str, Any]) -> RegistryConfig:
        cfg = cls(providers={k: dict(v or {}) for k, v in (raw.get("providers") or {}).items()})
        for name, p in (raw.get("profiles") or {}).items():
            chain = tuple(p.get("chain") or ())
            for ref in chain:
                split_ref(ref)
            cfg.profiles[name] = ChatProfile(
                name=name,
                chain=chain,
                max_out=int(p.get("max_out", 512)),
                timeout_s=float(p.get("timeout_s", 30)),
                temperature=float(p.get("temperature", 0.1)),
                reasoning_effort=(str(p["reasoning_effort"]) if p.get("reasoning_effort") else None),
                reasoning_budget=(int(p["reasoning_budget"]) if p.get("reasoning_budget") is not None else None),
            )
        for name, e in (raw.get("embeddings") or {}).items():
            provider, _ = split_ref(str(e["model"]))
            if provider == "meta":
                raise ProviderConfigError("Meta Llama API has no embedding endpoint (GL-ADR-030)")
            cfg.embeddings[name] = EmbeddingProfile(name=name, model=str(e["model"]), dimensions=int(e["dimensions"]))
        return cfg

    @classmethod
    def load(cls, path: str | Path) -> RegistryConfig:
        with open(path, encoding="utf8") as f:
            return cls.from_mapping(yaml.safe_load(f) or {})


class ProviderRegistry:
    """Builds and caches resilient models. One per process."""

    def __init__(
        self, config: RegistryConfig, *, allow_paid: bool | None = None, overrides: Mapping[str, str] | None = None
    ) -> None:
        self.config = config
        for name in config.profiles:  # this process's use case, for the operators' switches
            ops_flags.feature = ops_flags.feature or name.split(".")[0]
        if allow_paid is None:
            allow_paid = os.environ.get("AI_ALLOW_PAID_PROVIDERS", "false").lower() == "true"
        self.allow_paid = allow_paid
        self._overrides = dict(overrides or {})
        self._ollama: OllamaClient | None = None
        self._meta: MetaClient | None = None
        self._gates: dict[str, ConcurrencyGate] = {}
        self._breakers: dict[str, CircuitBreaker] = {}
        self._chats: dict[str, ResilientChat] = {}
        self._embeds: dict[str, ResilientEmbedding] = {}
        self._fakes: dict[str, FakeChat | FakeEmbedding] = {}
        self._validate()

    def _validate(self) -> None:
        refs = [r for p in self.config.profiles.values() for r in p.chain]
        refs += [e.model for e in self.config.embeddings.values()]
        for ref in refs:
            provider, _ = split_ref(ref)
            if provider in PAID_PROVIDERS:
                if not self.allow_paid:
                    raise ProviderConfigError(
                        f"{provider} is a paid provider; set AI_ALLOW_PAID_PROVIDERS=true after owner approval"
                    )
                if provider == "bedrock":
                    raise ProviderConfigError("bedrock adapter is not available yet")
                if provider == "meta" and not os.environ.get("META_API_KEY"):
                    raise ProviderConfigError("meta is configured but META_API_KEY is empty")

    def _provider_cfg(self, provider: str) -> dict[str, Any]:
        return self.config.providers.get(provider, {})

    def _gate(self, provider: str) -> ConcurrencyGate:
        if provider not in self._gates:
            cfg = self._provider_cfg(provider)
            self._gates[provider] = ConcurrencyGate(
                int(cfg.get("max_concurrency", 2)), float(cfg.get("queue_wait_s", 2.0))
            )
        return self._gates[provider]

    def _embed_gate(self, provider: str) -> ConcurrencyGate:
        key = f"{provider}#embed"
        if key not in self._gates:
            cfg = self._provider_cfg(provider)
            self._gates[key] = ConcurrencyGate(
                int(cfg.get("embed_concurrency", 4)), float(cfg.get("embed_queue_wait_s", 10.0))
            )
        return self._gates[key]

    def _breaker(self, ref: str) -> CircuitBreaker:
        if ref not in self._breakers:
            self._breakers[ref] = CircuitBreaker()
        return self._breakers[ref]

    def ollama_client(self) -> OllamaClient:
        if self._ollama is None:
            cfg = self._provider_cfg("ollama")
            base = os.environ.get("OLLAMA_BASE_URL") or str(cfg.get("base_url", "http://127.0.0.1:11434"))
            self._ollama = OllamaClient(base, max_connections=int(cfg.get("max_connections", 16)))
        return self._ollama

    def meta_client(self) -> MetaClient:
        if self._meta is None:
            cfg = self._provider_cfg("meta")
            base = os.environ.get("META_BASE_URL") or str(cfg.get("base_url", META_BASE_URL))
            self._meta = MetaClient(
                os.environ.get("META_API_KEY", ""), base, max_connections=int(cfg.get("max_connections", 16))
            )
        return self._meta

    def fake(self, ref: str) -> FakeChat | FakeEmbedding:
        """Test hook: the fake instance behind `fake:<id>` refs."""
        return self._fakes[ref]

    def _chat_model(self, ref: str) -> ChatModel:
        ref = self._overrides.get(ref, ref)
        provider, model = split_ref(ref)
        if provider == "ollama":
            cfg = self._provider_cfg("ollama")
            return OllamaChat(
                self.ollama_client(),
                model,
                num_ctx=int(cfg.get("num_ctx", 4096)),
                keep_alive=str(cfg.get("keep_alive", "30m")),
            )
        if provider == "meta":
            cfg = self._provider_cfg("meta")
            return MetaChat(
                self.meta_client(),
                model,
                reasoning_effort=str(cfg.get("reasoning_effort", "minimal")),
                reasoning_budget=int(cfg.get("reasoning_budget", 1024)),
            )
        if provider == "fake":
            inst = self._fakes.setdefault(ref, FakeChat(model))
            if not isinstance(inst, FakeChat):
                raise ProviderConfigError(f"{ref} is registered as an embedding fake")
            return inst
        raise ProviderConfigError(f"no chat adapter for {provider}")

    def chat(self, task: str) -> ResilientChat:
        if task not in self._chats:
            profile = self.config.profiles.get(task)
            if profile is None:
                raise ProviderConfigError(f"unknown task profile {task!r}")
            lanes = []
            for ref in profile.chain:
                model = self._chat_model(ref)
                lanes.append(_Lane(model=model, breaker=self._breaker(ref), gate=self._gate(model.provider)))
            self._chats[task] = ResilientChat(profile, lanes)
        return self._chats[task]

    def has_chat(self, task: str) -> bool:
        return task in self.config.profiles

    def embedder(self, name: str) -> ResilientEmbedding:
        if name not in self._embeds:
            profile = self.config.embeddings.get(name)
            if profile is None:
                raise ProviderConfigError(f"unknown embedding profile {name!r}")
            ref = self._overrides.get(profile.model, profile.model)
            provider, model_id = split_ref(ref)
            model: EmbeddingModel
            if provider == "ollama":
                model = OllamaEmbedding(self.ollama_client(), model_id, profile.dimensions)
            elif provider == "fake":
                inst = self._fakes.setdefault(ref, FakeEmbedding(model_id, profile.dimensions))
                if not isinstance(inst, FakeEmbedding):
                    raise ProviderConfigError(f"{ref} is registered as a chat fake")
                model = inst
            else:
                raise ProviderConfigError(f"no embedding adapter for {provider}")
            self._embeds[name] = ResilientEmbedding(
                profile, model, self._breaker(f"embed:{ref}"), self._embed_gate(provider)
            )
        return self._embeds[name]

    async def ping(self) -> dict[str, bool]:
        out: dict[str, bool] = {}
        if self._ollama is not None or any(
            split_ref(self._overrides.get(r, r))[0] == "ollama" for p in self.config.profiles.values() for r in p.chain
        ):
            out["ollama"] = await self.ollama_client().ping()
        if self._meta is not None or any(
            split_ref(self._overrides.get(r, r))[0] == "meta" for p in self.config.profiles.values() for r in p.chain
        ):
            out["meta"] = await self.meta_client().ping()
        return out

    async def aclose(self) -> None:
        if self._ollama is not None:
            await self._ollama.aclose()
        if self._meta is not None:
            await self._meta.aclose()
