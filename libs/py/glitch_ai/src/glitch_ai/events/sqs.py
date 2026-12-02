"""SQS consumer for domain events (event-backbone; mirrors the Go consumers).

- Long poll (10 messages / 20 s); the batch handler sees every message at once
  so it can bulk-write (one Elasticsearch _bulk per poll).
- A message is deleted only after the handler reports success for it; failures
  are redelivered and land in the DLQ after maxReceiveCount (5).
- Poison (bad JSON, unknown schema_version) is left for the DLQ, never retried
  in a hot loop. Unknown event types are the handler's to acknowledge.
- Visibility is extended while a slow batch is still running.
- Bodies are never logged.
- Each batch runs in a CONSUMER span continuing the producer's traceparent
  (SNS raw delivery turns the publisher's message attributes into SQS ones).
"""

from __future__ import annotations

import asyncio
import contextlib
import json
import logging
from collections.abc import Awaitable, Callable, Sequence
from dataclasses import dataclass, field
from typing import Any
from urllib.parse import urlparse

import aioboto3
from pydantic import BaseModel, Field, ValidationError

from glitch_ai.tracing import consumer_span

log = logging.getLogger("glitch_ai.sqs")

LOCAL_HOSTS = frozenset({"localhost", "127.0.0.1", "::1", "localstack", "glitch-localstack", "host.docker.internal"})
SUPPORTED_SCHEMA = 1


class EventEnvelope(BaseModel):
    event_id: str
    event_type: str
    schema_version: int = 1
    aggregate_type: str | None = None
    aggregate_id: str | None = None
    aggregate_version: int | None = None
    community_id: str | None = None
    channel_id: str | None = None
    occurred_at: str
    traceparent: str | None = None  # request that wrote the outbox row (R-12)
    payload: dict[str, Any] = Field(default_factory=dict)


@dataclass(frozen=True)
class Received:
    message_id: str
    receipt: str
    envelope: EventEnvelope
    trace: dict[str, str] = field(default_factory=dict)  # traceparent / tracestate of the producer


_TRACE_ATTRS = ("traceparent", "tracestate", "baggage")


def trace_carrier(message: dict[str, Any]) -> dict[str, str]:
    attrs = message.get("MessageAttributes") or {}
    out: dict[str, str] = {}
    for k in _TRACE_ATTRS:
        v = (attrs.get(k) or {}).get("StringValue")
        if isinstance(v, str) and v:
            out[k] = v
    return out


# Handler returns the message_ids it handled (applied or deliberately skipped).
BatchHandler = Callable[[Sequence[Received]], Awaitable[set[str]]]


def parse_envelope(body: str) -> EventEnvelope | None:
    try:
        env = EventEnvelope.model_validate(json.loads(body))
    except (ValueError, ValidationError):
        return None
    if env.schema_version > SUPPORTED_SCHEMA or not env.event_id or not env.event_type:
        return None
    return env


@dataclass(frozen=True)
class SqsConfig:
    queue_url: str
    endpoint: str
    region: str
    access_key_id: str
    secret_access_key: str
    max_messages: int = 10
    wait_s: int = 20
    visibility_s: int = 60

    def validate(self) -> None:
        host = urlparse(self.endpoint).hostname or ""
        if host not in LOCAL_HOSTS:
            raise ValueError("SQS endpoint must be LocalStack in this phase (local hosts only)")
        if not self.queue_url:
            raise ValueError("SQS queue URL is required")


class SqsConsumer:
    def __init__(self, cfg: SqsConfig, handler: BatchHandler) -> None:
        cfg.validate()
        self.cfg = cfg
        self.handler = handler
        self._session = aioboto3.Session()
        self._stop = asyncio.Event()

    def stop(self) -> None:
        self._stop.set()

    def _client(self) -> Any:
        return self._session.client(
            "sqs",
            endpoint_url=self.cfg.endpoint,
            region_name=self.cfg.region,
            aws_access_key_id=self.cfg.access_key_id,
            aws_secret_access_key=self.cfg.secret_access_key,
        )

    async def run(self) -> None:
        backoff = 1.0
        async with self._client() as sqs:
            while not self._stop.is_set():
                try:
                    resp = await sqs.receive_message(
                        QueueUrl=self.cfg.queue_url,
                        MaxNumberOfMessages=self.cfg.max_messages,
                        WaitTimeSeconds=self.cfg.wait_s,
                        VisibilityTimeout=self.cfg.visibility_s,
                        MessageAttributeNames=list(_TRACE_ATTRS),
                    )
                    backoff = 1.0
                except Exception:
                    log.warning("sqs receive failed", extra={"backoff_s": backoff}, exc_info=True)
                    with contextlib.suppress(TimeoutError):
                        await asyncio.wait_for(self._stop.wait(), timeout=backoff)
                    backoff = min(backoff * 2, 30.0)
                    continue
                messages = resp.get("Messages") or []
                if messages:
                    await self._process(sqs, messages)

    async def _process(self, sqs: Any, messages: list[dict[str, Any]]) -> None:
        batch: list[Received] = []
        for m in messages:
            env = parse_envelope(m.get("Body") or "")
            if env is None:
                log.warning("poison message left for DLQ", extra={"sqs_message_id": m.get("MessageId")})
                continue
            carrier = trace_carrier(m)
            if "traceparent" not in carrier and env.traceparent:
                carrier["traceparent"] = env.traceparent
            batch.append(Received(message_id=m["MessageId"], receipt=m["ReceiptHandle"], envelope=env, trace=carrier))
        if not batch:
            return
        heartbeat = asyncio.create_task(self._extend_visibility(sqs, batch))
        try:
            types = sorted({r.envelope.event_type for r in batch})
            with consumer_span(
                "sqs process",
                [r.trace for r in batch],
                **{"messaging.system": "aws_sqs", "glitch.event_types": types},
            ) as span:
                try:
                    done = await self.handler(batch)
                except Exception:
                    log.exception("batch handler failed", extra={"batch": len(batch)})
                    done = set()
                span.set_attribute("glitch.events_left_for_retry", len(batch) - len(done))
        finally:
            heartbeat.cancel()
            with contextlib.suppress(asyncio.CancelledError):
                await heartbeat
        entries = [{"Id": str(i), "ReceiptHandle": r.receipt} for i, r in enumerate(batch) if r.message_id in done]
        if entries:
            try:
                await sqs.delete_message_batch(QueueUrl=self.cfg.queue_url, Entries=entries)
            except Exception:
                # Redelivery is safe: every handler is idempotent.
                log.warning("sqs delete failed", extra={"count": len(entries)}, exc_info=True)
        failed = len(batch) - len(entries)
        if failed:
            log.warning("events left for retry", extra={"count": failed})

    async def _extend_visibility(self, sqs: Any, batch: Sequence[Received]) -> None:
        interval = max(5.0, self.cfg.visibility_s / 2)
        while True:
            await asyncio.sleep(interval)
            entries = [
                {"Id": str(i), "ReceiptHandle": r.receipt, "VisibilityTimeout": self.cfg.visibility_s}
                for i, r in enumerate(batch)
            ]
            try:
                await sqs.change_message_visibility_batch(QueueUrl=self.cfg.queue_url, Entries=entries)
            except Exception:
                log.warning("visibility extension failed", exc_info=True)
