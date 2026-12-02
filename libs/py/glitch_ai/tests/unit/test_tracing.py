"""Tracing (GL-ADR-061): server/consumer/client spans, propagation, sampling,
log correlation, and that user content never lands in a span."""

from __future__ import annotations

import asyncio
import json
import logging
from collections.abc import AsyncIterator, Iterator

import pytest
from fastapi import FastAPI
from fastapi.responses import StreamingResponse
from fastapi.testclient import TestClient
from opentelemetry import trace
from opentelemetry.sdk.trace import TracerProvider
from opentelemetry.sdk.trace.export import SimpleSpanProcessor
from opentelemetry.sdk.trace.export.in_memory_span_exporter import InMemorySpanExporter
from opentelemetry.sdk.trace.sampling import ALWAYS_ON, ParentBased
from opentelemetry.trace import SpanKind, StatusCode

from glitch_ai import telemetry, tracing
from glitch_ai.asgi import FASTAPI_TELEMETRY_OFF, ObservabilityMiddleware, http_requests
from glitch_ai.clients.grpc_base import GrpcAuthority
from glitch_ai.events.sqs import trace_carrier

_EXPORTER = InMemorySpanExporter()
_provider = TracerProvider(sampler=ParentBased(tracing.NoOrphanClients(ALWAYS_ON)))
_provider.add_span_processor(SimpleSpanProcessor(_EXPORTER))
trace.set_tracer_provider(_provider)

TID = "4bf92f3577b34da6a3ce929d0e0e4736"
PARENT = "00f067aa0ba902b7"
TP = f"00-{TID}-{PARENT}-01"


@pytest.fixture(autouse=True)
def _clear() -> Iterator[None]:
    _EXPORTER.clear()
    yield


def _app() -> FastAPI:
    app = FastAPI(telemetry=FASTAPI_TELEMETRY_OFF)  # type: ignore[arg-type]
    app.add_middleware(ObservabilityMiddleware, service="test")
    seen: dict[str, str] = {}
    app.state.seen = seen

    @app.get("/v1/items/{item_id}")
    async def item(item_id: str) -> dict[str, str]:
        rec = logging.LogRecord("t", logging.INFO, __file__, 1, "inside", None, None)
        seen["log"] = telemetry.JsonFormatter().format(rec)
        return {"id": item_id}

    @app.get("/v1/boom")
    async def boom() -> None:
        raise RuntimeError("x")

    @app.get("/v1/stream")
    async def stream() -> StreamingResponse:
        async def body() -> AsyncIterator[bytes]:
            for _ in range(3):
                await asyncio.sleep(0.05)
                yield b"data: x\n\n"

        return StreamingResponse(body(), media_type="text/event-stream")

    @app.get("/health/live")
    async def live() -> dict[str, str]:
        return {"status": "ok"}

    return app


def test_server_span_continues_caller_and_names_route() -> None:
    app = _app()
    before = http_requests.labels("test", "GET /v1/items/{item_id}", "GET", "200")._value.get()
    r = TestClient(app).get(
        "/v1/items/abc?q=private+question", headers={"traceparent": TP, "x-request-id": "req-12345678"}
    )
    assert r.status_code == 200 and r.headers["x-request-id"] == "req-12345678"
    (span,) = _EXPORTER.get_finished_spans()
    assert span.kind == SpanKind.SERVER and span.name == "GET /v1/items/{item_id}"
    assert format(span.context.trace_id, "032x") == TID
    assert span.parent is not None and format(span.parent.span_id, "016x") == PARENT
    attrs = dict(span.attributes or {})
    assert attrs["http.route"] == "GET /v1/items/{item_id}" and attrs["http.response.status_code"] == 200
    # The query string is user content: never recorded.
    assert "private" not in json.dumps(attrs)
    after = http_requests.labels("test", "GET /v1/items/{item_id}", "GET", "200")._value.get()
    assert after == before + 1
    # A log line inside the request opens this exact span.
    line = json.loads(app.state.seen["log"])
    assert line["trace_id"] == TID and line["span_id"] == format(span.context.span_id, "016x")
    assert line["request_id"] == "req-12345678"


def test_5xx_marks_span_error_and_health_is_untraced() -> None:
    c = TestClient(_app(), raise_server_exceptions=False)
    assert c.get("/v1/boom").status_code == 500
    assert c.get("/health/live").status_code == 200
    (span,) = _EXPORTER.get_finished_spans()
    assert span.name == "GET /v1/boom" and span.status.status_code == StatusCode.ERROR


def test_streamed_response_is_measured_to_the_last_byte() -> None:
    r = TestClient(_app()).get("/v1/stream")
    assert r.text.count("data:") == 3
    (span,) = _EXPORTER.get_finished_spans()
    assert span.end_time is not None and span.start_time is not None
    assert (span.end_time - span.start_time) / 1e9 >= 0.15


def test_consumer_span_single_parent_and_batch_links() -> None:
    other = f"00-{'a' * 32}-{'b' * 16}-01"
    with tracing.consumer_span("sqs process", [{"traceparent": TP}]):
        pass
    with tracing.consumer_span("sqs process", [{"traceparent": TP}, {"traceparent": other}, {}]):
        pass
    one, batch = _EXPORTER.get_finished_spans()
    assert one.kind == SpanKind.CONSUMER and format(one.context.trace_id, "032x") == TID
    assert batch.parent is None and len(batch.links) == 2
    assert dict(batch.attributes or {})["messaging.batch.message_count"] == 3


def test_trace_carrier_reads_sqs_attributes() -> None:
    msg = {
        "MessageAttributes": {
            "traceparent": {"DataType": "String", "StringValue": TP},
            "ce_id": {"DataType": "String", "StringValue": "e1"},
        }
    }
    assert trace_carrier(msg) == {"traceparent": TP}
    assert trace_carrier({}) == {}


async def test_grpc_call_injects_traceparent_and_opens_client_span() -> None:
    got: dict[str, object] = {}

    class Fn:
        _method = b"/glitch.community.v1.Authz/ReadableChannels"

        async def __call__(self, request: object, *, metadata: tuple, timeout: float) -> str:  # noqa: ASYNC109 (gRPC stub signature)
            got["metadata"] = dict(metadata)
            return "ok"

    auth = GrpcAuthority("127.0.0.1:1", "k")
    try:
        with tracing.tracer().start_as_current_span("parent", kind=SpanKind.SERVER):
            assert await auth.call(Fn(), object()) == "ok"
    finally:
        await auth.aclose()
    md = got["metadata"]
    assert isinstance(md, dict) and md["x-glitch-internal-key"] == "k"
    client, parent = _EXPORTER.get_finished_spans()
    assert client.kind == SpanKind.CLIENT and client.name == "/glitch.community.v1.Authz/ReadableChannels"
    assert md["traceparent"].split("-")[2] == format(client.context.span_id, "016x")
    assert client.parent is not None and client.parent.span_id == parent.context.span_id


def test_orphan_client_spans_are_not_sampled() -> None:
    with tracing.tracer().start_as_current_span("db poll", kind=SpanKind.CLIENT):
        pass
    with tracing.tracer().start_as_current_span("ping", attributes={"db.system": "elasticsearch"}):
        pass
    with (
        tracing.tracer().start_as_current_span("job", kind=SpanKind.CONSUMER),
        tracing.tracer().start_as_current_span("db query", kind=SpanKind.CLIENT),
    ):
        pass
    names = sorted(s.name for s in _EXPORTER.get_finished_spans())
    assert names == ["db query", "job"]


def test_model_span_ends_once_with_usage() -> None:
    with tracing.tracer().start_as_current_span("ask", kind=SpanKind.SERVER):
        span = tracing.start_model_span("chat", "ollama", "qwen2.5:7b", "ask.answer")
        tracing.end_model_span(span, "ok", tokens_in=120, tokens_out=40)
        tracing.end_model_span(span, "incomplete")  # no-op
        bad = tracing.start_model_span("chat", "ollama", "qwen2.5:7b", "ask.answer", lane_index=1, retry=True)
        tracing.end_model_span(bad, "timeout")
    spans = {s.name + str(dict(s.attributes or {}).get("glitch.ai.lane")): s for s in _EXPORTER.get_finished_spans()}
    ok = spans["chat qwen2.5:7b0"]
    attrs = dict(ok.attributes or {})
    assert attrs["glitch.ai.outcome"] == "ok" and attrs["gen_ai.usage.input_tokens"] == 120
    assert ok.status.status_code != StatusCode.ERROR
    assert spans["chat qwen2.5:7b1"].status.status_code == StatusCode.ERROR


def test_tracing_off_without_endpoint(monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.delenv("OTEL_EXPORTER_OTLP_ENDPOINT", raising=False)
    assert tracing.setup_tracing("x") is False
