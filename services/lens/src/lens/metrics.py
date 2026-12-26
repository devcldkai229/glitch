"""Lens metrics (GL-ADR-061: bounded labels only, never ids, paths or text)."""

from __future__ import annotations

from prometheus_client import Counter, Gauge, Histogram


class _Metrics:
    def __init__(self) -> None:
        self.settings_changes = Counter("lens_settings_changes_total", "Channel Lens settings changes", ["action"])
        self.audit_events = Counter(
            "lens_audit_events_total",
            "Audit rows written with their change (lens.audit_events), by action and actor type",
            ["action", "actor_type"],
        )
        self.audit_expired = Counter(
            "lens_audit_events_expired_total", "Audit rows deleted by the 30-day retention (janitor)"
        )
        self.parse = Counter("lens_parse_total", "Parse jobs by format and outcome", ["format", "outcome"])
        self.parse_seconds = Histogram(
            "lens_parse_duration_seconds",
            "One file: download, parse, chunk and store",
            ["format"],
            buckets=(0.1, 0.5, 1, 2, 5, 10, 30, 60, 120),
        )
        self.ocr_pages = Counter("lens_ocr_pages_total", "Pages or images sent to OCR", ["outcome"])
        self.discovery = Counter("lens_discovery_total", "Attachment discovery passes by outcome", ["outcome"])
        self.budget_refusals = Counter("lens_budget_refusals_total", "Hard budget refusals", ["workload"])
        self.purge_seconds = Histogram(
            "lens_purge_duration_seconds",
            "Source removed to purge finished (Q3: under 300 s)",
            buckets=(1, 5, 15, 30, 60, 120, 300, 600),
        )
        self.purge_oldest_age = Gauge(
            "lens_purge_oldest_age_seconds", "Age of the oldest source still waiting for its purge"
        )
        self.outbox = Counter("lens_outbox_total", "Outbox relay by outcome", ["outcome"])
        self.outbox_pending = Gauge("lens_outbox_pending", "Outbox rows not yet published")
        self.jobs_pending = Gauge("lens_jobs_pending", "Open jobs by kind", ["kind"])
        self.jobs_oldest = Gauge(
            "lens_jobs_oldest_due_seconds", "Seconds the oldest runnable job has waited, by kind", ["kind"]
        )
        self.discovery_lag = Gauge(
            "lens_discovery_lag_seconds", "Seconds the most overdue Lens channel has waited for its attachment scan"
        )
        self.events = Counter(
            "lens_events_total", "Domain events consumed (S1) by type and outcome", ["event_type", "outcome"]
        )
        self.worker_last = Gauge("lens_worker_last_run_timestamp_seconds", "Unix time of the last loop pass", ["role"])
        self.github_connects = Counter("lens_github_connects_total", "GitHub connect steps that succeeded", ["step"])
        self.github_webhooks = Counter("lens_github_webhooks_total", "Verified GitHub deliveries by event", ["event"])
        self.sync = Counter("lens_sync_total", "GitHub and URL sync passes by kind and outcome", ["kind", "outcome"])
        self.sync_files = Counter("lens_sync_files_total", "Files seen by sync by action", ["kind", "action"])
        self.asks = Counter("lens_asks_total", "Quick Ask outcomes", ["status", "model_scope"])
        self.ask_seconds = Histogram(
            "lens_ask_duration_seconds",
            "Quick Ask, first event to done (model answers only)",
            buckets=(0.5, 1, 2, 5, 10, 20, 45, 90),
        )
        self.citations_dropped = Counter("lens_citations_dropped_total", "Model citations removed as unknown")
        self.dependency_errors = Counter(
            "lens_dependency_errors_total", "Calls to other services that failed", ["dependency"]
        )


metrics = _Metrics()
