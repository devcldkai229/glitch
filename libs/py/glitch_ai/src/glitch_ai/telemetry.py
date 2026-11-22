"""Logging and metrics shared by AI services.

Logs are JSON lines with ids, hashes and lengths only: never prompts, message
bodies, answers, tokens or keys (foundation §4 "PII trong log").
"""

from __future__ import annotations

import hashlib
import json
import logging
import sys
import time
from typing import Any

from prometheus_client import Counter, Histogram

_RESERVED = set(logging.makeLogRecord({}).__dict__) | {"message", "asctime"}


class JsonFormatter(logging.Formatter):
    def format(self, record: logging.LogRecord) -> str:
        out: dict[str, Any] = {
            "ts": time.strftime("%Y-%m-%dT%H:%M:%S", time.gmtime(record.created)) + f".{int(record.msecs):03d}Z",
            "level": record.levelname.lower(),
            "logger": record.name,
            "msg": record.getMessage(),
        }
        for k, v in record.__dict__.items():
            if k not in _RESERVED and not k.startswith("_"):
                out[k] = v
        if record.exc_info and record.exc_info[0] is not None:
            out["error"] = record.exc_info[0].__name__
        return json.dumps(out, default=str, ensure_ascii=False)


def setup_logging(service: str, level: str = "INFO") -> None:
    handler = logging.StreamHandler(sys.stdout)
    handler.setFormatter(JsonFormatter())
    root = logging.getLogger()
    root.handlers[:] = [handler]
    root.setLevel(level.upper())
    for noisy in ("httpx", "httpcore", "elastic_transport", "botocore", "aiobotocore", "urllib3"):
        logging.getLogger(noisy).setLevel(logging.WARNING)
    logging.getLogger(service).info("logging ready", extra={"service": service})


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
