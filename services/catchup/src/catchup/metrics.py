"""Catch-up metrics (GL-ADR-061: bounded labels only, never ids or text)."""

from __future__ import annotations

from prometheus_client import Counter, Gauge, Histogram


class _Metrics:
    def __init__(self) -> None:
        self.digests = Counter("catchup_digests_total", "Digest requests by outcome", ["kind", "outcome"])
        self.digest_seconds = Histogram(
            "catchup_digest_duration_seconds",
            "Request to digest served (cache hits included)",
            ["kind"],
            buckets=(0.1, 0.5, 1, 2, 4, 8, 15, 30, 60),
        )
        self.segments = Counter("catchup_segments_total", "Segment summaries by outcome", ["source", "outcome"])
        self.citations_dropped = Counter(
            "catchup_citations_dropped_total", "Digest entries dropped by the citation or serving check", ["stage"]
        )
        self.daily = Counter("catchup_daily_runs_total", "Daily digest runs by outcome", ["outcome"])
        self.outbox = Counter("catchup_outbox_total", "Outbox relay by outcome", ["outcome"])
        self.outbox_pending = Gauge("catchup_outbox_pending", "Outbox rows not yet published")
        self.warmer_last = Gauge("catchup_warmer_last_run_timestamp_seconds", "Unix time of the last warmer pass")
        self.feedback = Counter("catchup_feedback_total", "Digest feedback", ["rating"])
        self.dependency_errors = Counter(
            "catchup_dependency_errors_total", "Calls to other services that failed", ["dependency"]
        )


metrics = _Metrics()
