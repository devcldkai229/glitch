"""Q&A metrics (GL-ADR-061: bounded labels only, never ids or text)."""

from __future__ import annotations

from prometheus_client import Counter, Gauge, Histogram


class _Metrics:
    def __init__(self) -> None:
        self.detected = Counter("qa_messages_scanned_total", "Messages the detector looked at", ["outcome"])
        self.answers = Counter("qa_answers_total", "Answer attempts by outcome", ["mode", "outcome"])
        self.answer_seconds = Histogram(
            "qa_answer_duration_seconds",
            "Claim to suggestion delivered or skipped",
            buckets=(0.5, 1, 2, 4, 8, 15, 30, 60),
        )
        self.citations_dropped = Counter(
            "qa_citations_dropped_total", "Answers refused by the citation check", ["reason"]
        )
        self.bot_posts = Counter("qa_bot_messages_total", "Public GLITCH Assistant messages", ["outcome"])
        self.feedback = Counter("qa_feedback_total", "Feedback on suggestions", ["verdict"])
        self.cards = Counter("qa_cards_total", "Curator outcomes", ["outcome"])
        self.poll_lag = Gauge("qa_detector_last_poll_timestamp_seconds", "Unix time of the last finished poll")
        self.dependency_errors = Counter(
            "qa_dependency_errors_total", "Calls to other services that failed", ["dependency"]
        )


metrics = _Metrics()
