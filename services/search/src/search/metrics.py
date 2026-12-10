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
lens_retrieval = Counter(
    "search_lens_retrieval_total",
    "Lens retrievals by mode (hybrid: BM25+kNN fused; lexical: no embedder; lexical_fallback: vector leg failed)",
    ["mode"],
)
lens_vectors = Counter(
    "search_lens_vectors_total",
    "Lens chunk vectors (embedded: at index time; deferred: embedder failed, left for backfill; "
    "backfilled: filled later; failed: a backfill batch failed)",
    ["outcome"],
)
lens_vectors_missing = Gauge("search_lens_vectors_missing", "Lens chunks without the current model's vector")
dirty_channels = Gauge("search_dirty_channels", "Channels waiting in the chunk queue")
dirty_oldest = Gauge("search_dirty_oldest_seconds", "Age of the oldest entry in the chunk queue")


def serve(port: int) -> None:
    """Loopback only: Prometheus reaches it through host.docker.internal."""
    start_http_server(port, addr=os.environ.get("METRICS_BIND") or "127.0.0.1")
