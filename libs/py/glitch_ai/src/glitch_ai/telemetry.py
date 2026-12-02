"""Logging and metrics shared by AI services.

Logs follow the GLITCH logging contract (docs/observability/logging-contract.md,
GL-ADR-061): one JSON line per event on stderr with time, level, msg, service,
unit and, inside a request or an event, trace_id / span_id / request_id /
correlation_id / causation_id taken from the caller (W3C traceparent,
X-Request-Id, CloudEvents id). Ids, hashes and lengths only: never prompts,
message bodies, answers, tokens or keys (foundation §4 "PII trong log");
values under secret-looking keys, and JWT / bearer / Slack-hook / AWS-key
shaped strings, are replaced by [REDACTED].
"""

from __future__ import annotations

import contextvars
import hashlib
import json
import logging
import re
import sys
import time
import uuid
from collections.abc import Mapping
from typing import Any

from prometheus_client import Counter, Histogram

from glitch_ai.tracing import current_ids

_RESERVED = set(logging.makeLogRecord({}).__dict__) | {"message", "asctime"}

REDACTED = "[REDACTED]"
_SECRET_WORDS = (
    "authorization",
    "password",
    "secret",
    "token",
    "cookie",
    "signature",
    "api_key",
    "apikey",
    "checksum",
    "cvc",
    "card_number",
    "webhook_url",
    "refresh",
    "credential",
    "body",
    "payload",
    "message_body",
    "prompt",
    "answer",
    "content",
)
_ALLOWED = {"token_use", "tokens", "token_count", "body_bytes", "content_length", "content_type", "prompt_tokens"}
_SECRET_VALUES = [
    re.compile(r"eyJ[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}"),
    re.compile(r"(?i)bearer\s+[A-Za-z0-9._~+/=-]{16,}"),
    re.compile(r"https://hooks\.slack\.com/services/\S+"),
    re.compile(r"\b(?:AKIA|ASIA)[A-Z0-9]{16}\b"),
]
_TRACEPARENT = re.compile(r"^00-([0-9a-f]{32})-([0-9a-f]{16})-[0-9a-f]{2}$")
_REQUEST_ID = re.compile(r"^[A-Za-z0-9._:-]{8,64}$")

# Correlation of the current request or event (asyncio-safe).
_ctx: contextvars.ContextVar[dict[str, str] | None] = contextvars.ContextVar("glitch_log_ctx", default=None)
_identity = {"service": "unknown", "unit": "api"}


def key_is_secret(key: str) -> bool:
    k = key.lower()
    if k in _ALLOWED:
        return False
    return any(k == w or k.endswith("_" + w) or k.startswith(w + "_") for w in _SECRET_WORDS)


def redact(value: Any) -> Any:
    if isinstance(value, str):
        for rx in _SECRET_VALUES:
            value = rx.sub(REDACTED, value)
        return value
    if isinstance(value, Mapping):
        return {k: (REDACTED if key_is_secret(str(k)) else redact(v)) for k, v in value.items()}
    if isinstance(value, (list, tuple)):
        return [redact(v) for v in value]
    return value


def bind_context(
    traceparent: str | None = None,
    request_id: str | None = None,
    causation_id: str | None = None,
) -> contextvars.Token[dict[str, str] | None]:
    """Sets the correlation ids of the current request or event; returns a
    token for reset_context. Invalid values are ignored (a new request id is
    generated), so a client cannot inject arbitrary text into logs."""
    out: dict[str, str] = {}
    m = _TRACEPARENT.match((traceparent or "").strip().lower())
    if m and m.group(1) != "0" * 32:
        out["trace_id"], out["span_id"] = m.group(1), m.group(2)
    rid = request_id if request_id and _REQUEST_ID.match(request_id) else str(uuid.uuid4())
    out["request_id"] = rid
    out["correlation_id"] = rid
    if causation_id and _REQUEST_ID.match(causation_id):
        out["causation_id"] = causation_id
    return _ctx.set(out)


def reset_context(token: contextvars.Token[dict[str, str] | None]) -> None:
    _ctx.reset(token)


def current_context() -> dict[str, str]:
    return dict(_ctx.get() or {})


class JsonFormatter(logging.Formatter):
    def format(self, record: logging.LogRecord) -> str:
        t = time.gmtime(record.created)
        out: dict[str, Any] = {
            "time": time.strftime("%Y-%m-%dT%H:%M:%S", t) + f".{int(record.msecs):03d}Z",
            "level": "WARN"
            if record.levelname == "WARNING"
            else ("ERROR" if record.levelname == "CRITICAL" else record.levelname),
            "msg": redact(record.getMessage()),
            "service": _identity["service"],
            "unit": _identity["unit"],
            "logger": record.name,
        }
        out.update(_ctx.get() or {})
        # The active span wins over the caller's ids: span_id is then this
        # service's span, so a log line opens the exact span in Jaeger.
        ids = current_ids()
        if ids is not None:
            out["trace_id"], out["span_id"] = ids
        for k, v in record.__dict__.items():
            if k not in _RESERVED and not k.startswith("_") and k not in ("service", "unit"):
                out[k] = REDACTED if key_is_secret(k) else redact(v)
        if record.exc_info and record.exc_info[0] is not None:
            out["error"] = record.exc_info[0].__name__
        return json.dumps(out, default=str, ensure_ascii=False)


def setup_logging(service: str, level: str = "INFO", unit: str = "api") -> None:
    """JSON logs on stderr (like the Go services, so the Collector tails them)."""
    _identity["service"], _identity["unit"] = service, unit
    handler = logging.StreamHandler(sys.stderr)
    handler.setFormatter(JsonFormatter())
    root = logging.getLogger()
    root.handlers[:] = [handler]
    root.setLevel(level.upper())
    for noisy in ("httpx", "httpcore", "elastic_transport", "botocore", "aiobotocore", "urllib3"):
        logging.getLogger(noisy).setLevel(logging.WARNING)
    logging.getLogger(service).info("logging ready")


def fingerprint(text: str) -> str:
    """Short stable hash for correlating a text in logs without logging it."""
    return hashlib.sha256(text.encode()).hexdigest()[:16]


class _Metrics:
    def __init__(self) -> None:
        self.requests = Counter("ai_requests_total", "Model calls", ["task", "provider", "outcome"])
        self.tokens = Counter("ai_tokens_total", "Model tokens", ["task", "provider", "direction"])
        self.latency = Histogram(
            "ai_latency_seconds",
            "Model call latency",
            ["task", "provider"],
            buckets=(0.05, 0.1, 0.25, 0.5, 1, 2, 3, 5, 8, 13, 21, 34, 60),
        )
        self.fallback = Counter("ai_fallback_total", "Answers served by a fallback model", ["task"])
        self.abstain = Counter("ai_abstain_total", "Abstained answers", ["task", "reason"])
        self.citation_dropped = Counter("ai_citation_dropped_total", "Citations removed by the validator", ["task"])
        self.cache = Counter("ai_cache_total", "AI cache lookups", ["cache", "outcome"])


metrics = _Metrics()
