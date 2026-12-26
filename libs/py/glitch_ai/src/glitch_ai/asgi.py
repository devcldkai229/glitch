"""ASGI middleware: the Python twin of Go's obs.HTTP (GL-ADR-061).

Per request:
- a SERVER span continuing the caller's W3C traceparent, named by the route
  pattern ("POST /v1/ask"), open until the last body byte is sent, so a
  streamed answer (SSE) is measured end to end;
- RED metrics with the same names and labels as the Go services
  (http_server_requests_total, http_server_request_duration_seconds), so the
  SLO rules and dashboards treat every service alike;
- the logging context (request_id echoed in X-Request-Id, trace ids).

Health probes get neither span nor metric. Query strings, bodies and headers
are never recorded: a search query or a question is user content.
"""

from __future__ import annotations

import time
from collections.abc import Awaitable, Callable, MutableMapping
from typing import Any

from prometheus_client import Counter, Histogram

from glitch_ai.telemetry import bind_context, current_context, reset_context
from glitch_ai.tracing import mark_error, server_span

Scope = MutableMapping[str, Any]
Message = MutableMapping[str, Any]
Receive = Callable[[], Awaitable[Message]]
Send = Callable[[Message], Awaitable[None]]
ASGIApp = Callable[[Scope, Receive, Send], Awaitable[None]]

HEALTH_PATHS = frozenset({"/health/live", "/health/ready"})

# Pass as FastAPI(telemetry=FASTAPI_TELEMETRY_OFF). FastAPI >= 0.16x traces by
# itself once a tracer provider exists: its server span records url.query (a
# search query is user content) and its log bridge records exception messages.
# This middleware replaces it; one SERVER span per request, not two.
FASTAPI_TELEMETRY_OFF: dict[str, Any] = {
    "tracing": False,
    "metrics": False,
    "logs": False,
    "operation_spans": False,
}

http_requests = Counter(
    "http_server_requests_total",
    "HTTP requests by route pattern, method and status code.",
    ["service", "route", "method", "code"],
)
http_duration = Histogram(
    "http_server_request_duration_seconds",
    "HTTP request latency by route pattern.",
    ["service", "route", "method"],
    buckets=(0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10),
)


def _route(scope: Scope) -> str:
    r = scope.get("route")
    path = getattr(r, "path", None) or getattr(r, "path_format", None)
    return f"{scope.get('method', 'GET')} {path}" if path else "unmatched"


class ObservabilityMiddleware:
    def __init__(self, app: ASGIApp, service: str) -> None:
        self.app = app
        self.service = service

    async def __call__(self, scope: Scope, receive: Receive, send: Send) -> None:
        if scope.get("type") != "http" or scope.get("path") in HEALTH_PATHS:
            await self.app(scope, receive, send)
            return
        headers = {k.decode("latin-1"): v.decode("latin-1") for k, v in scope.get("headers") or []}
        method = scope.get("method", "GET")
        start = time.perf_counter()
        status = {"code": 500}
        token = bind_context(headers.get("traceparent"), headers.get("x-request-id"))
        try:
            with server_span(method, headers, **{"http.request.method": method}) as span:
                span.set_attribute("glitch.request_id", current_context()["request_id"])

                async def send_wrapper(message: Message) -> None:
                    if message["type"] == "http.response.start":
                        status["code"] = int(message["status"])
                        message.setdefault("headers", [])
                        message["headers"] = [
                            *message["headers"],
                            (b"x-request-id", current_context()["request_id"].encode()),
                        ]
                    await send(message)

                try:
                    await self.app(scope, receive, send_wrapper)
                finally:
                    route = _route(scope)
                    span.update_name(route)
                    span.set_attribute("http.route", route)
                    span.set_attribute("http.response.status_code", status["code"])
                    if status["code"] >= 500:
                        mark_error(span, str(status["code"]))
                    http_requests.labels(self.service, route, method, str(status["code"])).inc()
                    http_duration.labels(self.service, route, method).observe(time.perf_counter() - start)
        finally:
            reset_context(token)
