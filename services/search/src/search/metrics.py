"""Search worker metrics (GL-ADR-061). Labels are bounded: never a user, a
community, a channel or any text. HTTP RED and AI model metrics come from
glitch_ai (asgi, telemetry); these cover the background pipeline."""

from __future__ import annotations

import os

from prometheus_client import Counter, Gauge, start_http_server

index_events = Counter(
    "search_index_events_total",
    "Domain events handled by the indexer (ok: acked; failed: left for SQS redelivery)",
    ["outcome"],
)
chunk_claims = Counter(
    "search_chunk_claims_total",
    "Dirty channels processed by the chunker (retry: released with backoff after an error)",
    ["outcome"],
)
lens_events = Counter(
    "search_lens_events_total",
    "Lens events handled by the lens indexer (ok: acked, stale ones included; failed: left for redelivery)",
    ["outcome"],
)
dirty_channels = Gauge("search_dirty_channels", "Channels waiting in the chunk queue")
dirty_oldest = Gauge("search_dirty_oldest_seconds", "Age of the oldest entry in the chunk queue")


def serve(port: int) -> None:
    """Loopback only: Prometheus reaches it through host.docker.internal."""
    start_http_server(port, addr=os.environ.get("METRICS_BIND") or "127.0.0.1")
