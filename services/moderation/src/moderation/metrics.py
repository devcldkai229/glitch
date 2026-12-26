"""Moderation metrics (GL-ADR-061: bounded labels only, never ids or text)."""

from __future__ import annotations

from prometheus_client import Counter, Gauge, Histogram


class _Metrics:
    def __init__(self) -> None:
        self.messages = Counter("moderation_messages_total", "Messages looked at, by outcome", ["outcome"])
        self.findings = Counter("moderation_findings_total", "Findings filed", ["stage", "category", "action"])
        self.outcomes = Counter("moderation_outcomes_total", "People's verdict on findings", ["stage", "outcome"])
        self.ai_skipped = Counter(
            "moderation_ai_skipped_total", "Messages judged by rules alone because a model did not answer", ["stage"]
        )
        self.age = Histogram(
            "moderation_decision_age_seconds",
            "Message sent to finding filed",
            buckets=(0.5, 1, 2, 5, 10, 30, 60, 300, 1800),
        )
        self.dependency_errors = Counter(
            "moderation_dependency_errors_total", "Calls to other services that failed", ["dependency"]
        )
        self.last_batch = Gauge("moderation_worker_last_ok_timestamp_seconds", "Unix time the worker was last healthy")


metrics = _Metrics()
