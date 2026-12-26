"""OpenTelemetry traces for AI services (GL-ADR-061, docs/observability/tracing.md).

Mirrors libs/go/platform/obs:

- OTEL_EXPORTER_OTLP_ENDPOINT (e.g. http://127.0.0.1:4318) turns tracing on;
  unset leaves the no-op provider, so spans cost nothing.
- OTEL_TRACES_SAMPLER_ARG is the head ratio (default 1); parent-based, so a
  sampled caller keeps the whole trace. Tail sampling is the Collector's job.
- Export is batched on a background thread with a bounded queue: a dead
  Collector drops spans, it never slows a request.
- Propagation is W3C traceparent + baggage, the same as the Go services, so a
  trace continues BFF -> Search -> Community/Identity (gRPC) and
  Messaging outbox -> SNS/SQS -> indexer.

Span attributes are ids, enums, sizes and durations only. Never a query text,
prompt, answer, message body or token (logging-contract.md section 4).
"""

from __future__ import annotations

import os
import socket
from collections.abc import Iterator, Mapping, MutableMapping
from contextlib import contextmanager
from typing import Any

from opentelemetry import context as otel_context
from opentelemetry import propagate, trace
from opentelemetry.context import Context
from opentelemetry.exporter.otlp.proto.http.trace_exporter import OTLPSpanExporter
from opentelemetry.instrumentation.asyncpg import AsyncPGInstrumentor
from opentelemetry.sdk.resources import Resource
from opentelemetry.sdk.trace import TracerProvider
from opentelemetry.sdk.trace.export import BatchSpanProcessor
from opentelemetry.sdk.trace.sampling import (
    Decision,
    ParentBased,
    Sampler,
    SamplingResult,
    TraceIdRatioBased,
)
from opentelemetry.trace import Link, Span, SpanKind, Status, StatusCode
from opentelemetry.util.types import Attributes

_state: dict[str, Any] = {"provider": None}


# Kinds that may start a trace: a request, a consumed message or job, a published message.
_ENTRY_KINDS = frozenset({SpanKind.SERVER, SpanKind.CONSUMER, SpanKind.PRODUCER})


class NoOrphanClients(Sampler):
    """Root sampler: a trace starts only at an entry point (SERVER, CONSUMER,
    PRODUCER). A CLIENT or INTERNAL span without a parent (a worker's idle DB
    poll, a health-check Elasticsearch ping: the ES client marks its spans
    INTERNAL and sets db.system after start) starts no trace. Everything else follows
    the wrapped ratio sampler."""

    def __init__(self, root: Sampler) -> None:
        self._root = root

    def should_sample(
        self,
        parent_context: Context | None,
        trace_id: int,
        name: str,
        kind: SpanKind | None = None,
        attributes: Attributes = None,
        links: Any = None,
        trace_state: Any = None,
    ) -> SamplingResult:
        if kind not in _ENTRY_KINDS:
            return SamplingResult(Decision.DROP)
        return self._root.should_sample(parent_context, trace_id, name, kind, attributes, links, trace_state)

    def get_description(self) -> str:
        return f"NoOrphanClients{{{self._root.get_description()}}}"


def setup_tracing(service: str, unit: str = "api") -> bool:
    """Installs the global tracer provider. Returns False (no-op) when no
    endpoint is configured. Safe to call once per process."""
    endpoint = (os.environ.get("OTEL_EXPORTER_OTLP_ENDPOINT") or "").strip().rstrip("/")
    if not endpoint or _state["provider"] is not None:
        return _state["provider"] is not None
    ratio = 1.0
    try:
        v = float(os.environ.get("OTEL_TRACES_SAMPLER_ARG", "1"))
        if 0.0 <= v <= 1.0:
            ratio = v
    except ValueError:
        pass
    resource = Resource.create(
        {
            "service.name": service,
            "service.instance.id": f"{unit}@{socket.gethostname()}",
            "glitch.unit": unit,
        }
    )
    provider = TracerProvider(resource=resource, sampler=ParentBased(NoOrphanClients(TraceIdRatioBased(ratio))))
    provider.add_span_processor(
        BatchSpanProcessor(
            OTLPSpanExporter(endpoint=endpoint + "/v1/traces", timeout=5),
            max_queue_size=2048,
            max_export_batch_size=512,
            schedule_delay_millis=2000,
        )
    )
    trace.set_tracer_provider(provider)
    _state["provider"] = provider
    # asyncpg: one CLIENT span per query, SQL text only (parameters are not
    # captured). Elasticsearch 8.13+ traces itself through the global provider
    # (request bodies are not captured by default).
    AsyncPGInstrumentor().instrument()  # type: ignore[no-untyped-call]
    return True


def shutdown_tracing() -> None:
    provider = _state["provider"]
    if provider is not None:
        provider.shutdown()


def tracer() -> trace.Tracer:
    return trace.get_tracer("glitch_ai")


def current_ids() -> tuple[str, str] | None:
    """(trace_id, span_id) of the active recording span, for log correlation."""
    sc = trace.get_current_span().get_span_context()
    if not sc.is_valid:
        return None
    return format(sc.trace_id, "032x"), format(sc.span_id, "016x")


def inject(carrier: MutableMapping[str, str]) -> MutableMapping[str, str]:
    """Writes traceparent / tracestate / baggage of the active span."""
    propagate.inject(carrier)
    return carrier


def extract(carrier: Mapping[str, str]) -> otel_context.Context:
    return propagate.extract(carrier)


def mark_error(span: Span, error: BaseException | str) -> None:
    name = error if isinstance(error, str) else type(error).__name__
    span.set_attribute("error.type", name)
    span.set_status(Status(StatusCode.ERROR, name))


@contextmanager
def server_span(name: str, headers: Mapping[str, str], **attributes: Any) -> Iterator[Span]:
    """SERVER span continuing the caller's traceparent (HTTP middleware)."""
    with tracer().start_as_current_span(
        name, context=extract(headers), kind=SpanKind.SERVER, attributes=attributes
    ) as span:
        yield span


@contextmanager
def client_span(name: str, **attributes: Any) -> Iterator[Span]:
    """CLIENT span for an outbound call. Exceptions mark the span as failed and propagate."""
    with tracer().start_as_current_span(
        name, kind=SpanKind.CLIENT, attributes=attributes, record_exception=False
    ) as span:
        try:
            yield span
        except BaseException as e:
            mark_error(span, e)
            raise


@contextmanager
def consumer_span(name: str, carriers: list[Mapping[str, str]], **attributes: Any) -> Iterator[Span]:
    """CONSUMER span for a batch of messages. One message: its producer is the
    parent, so the trace reads request -> outbox -> consumer. Several: the span
    links to every producer (OTel messaging conventions for batch receive)."""
    parent: otel_context.Context | None = None
    links: list[Link] = []
    if len(carriers) == 1:
        parent = extract(carriers[0])
    else:
        for c in carriers:
            sc = trace.get_current_span(extract(c)).get_span_context()
            if sc.is_valid:
                links.append(Link(sc))
    with tracer().start_as_current_span(
        name,
        context=parent,
        kind=SpanKind.CONSUMER,
        links=links,
        attributes={"messaging.batch.message_count": len(carriers), **attributes},
        record_exception=False,
    ) as span:
        try:
            yield span
        except BaseException as e:
            mark_error(span, e)
            raise


def start_model_span(
    operation: str, provider: str, model_id: str, task: str, *, lane_index: int = 0, retry: bool = False
) -> Span:
    """CLIENT span of one model call (one lane attempt), GenAI conventions.
    Started, not made current: the caller ends it with end_model_span."""
    return tracer().start_span(
        f"{operation} {model_id}",
        kind=SpanKind.CLIENT,
        attributes={
            "gen_ai.operation.name": operation,
            "gen_ai.provider.name": provider,
            "gen_ai.request.model": model_id,
            "glitch.ai.task": task,
            "glitch.ai.lane": lane_index,
            "glitch.ai.retry": retry,
        },
    )


def end_model_span(span: Span, outcome: str, *, tokens_in: int = 0, tokens_out: int = 0) -> None:
    """Ends the span once; later calls are no-ops (a span that already ended
    is no longer recording)."""
    if not span.is_recording():
        return
    span.set_attribute("glitch.ai.outcome", outcome)
    if tokens_in or tokens_out:
        span.set_attribute("gen_ai.usage.input_tokens", tokens_in)
        span.set_attribute("gen_ai.usage.output_tokens", tokens_out)
    if outcome not in ("ok", "cancelled"):
        mark_error(span, outcome)
    span.end()
