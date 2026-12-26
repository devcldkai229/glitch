"""Interpreter metrics (GL-ADR-061: bounded labels only, never ids or text)."""

from __future__ import annotations

from prometheus_client import Counter, Gauge, Histogram


class _Metrics:
    def __init__(self) -> None:
        self.translations = Counter(
            "interpreter_translations_total",
            "Translations by kind (message|caption) and outcome",
            ["kind", "outcome"],
        )
        self.translation_seconds = Histogram(
            "interpreter_translation_seconds",
            "End-to-end translation latency",
            ["kind"],
            buckets=(0.05, 0.25, 0.5, 1, 2, 3, 5, 8, 13, 21, 45),
        )
        self.active_sessions = Gauge("speech_active_sessions", "Speech sessions captured by this worker", ["status"])
        self.final_lag = Histogram(
            "speech_final_lag_seconds",
            "End of utterance to final caption published",
            buckets=(0.25, 0.5, 1, 1.5, 2, 3, 5, 8, 13),
        )
        self.stt_seconds = Histogram(
            "speech_stt_seconds", "Speech-to-text inference time per utterance", buckets=(0.1, 0.25, 0.5, 1, 2, 4, 8)
        )
        self.gaps = Counter("speech_gap_seconds_total", "Audio not transcribed, by reason (bounded)", ["reason"])
        self.consent = Counter("speech_consent_decisions_total", "Consent decisions", ["decision"])
        self.delivery = Counter(
            "interpreter_caption_delivery_total", "Caption events written to listeners", ["mode", "outcome"]
        )
        self.sessions_ended = Counter("speech_sessions_ended_total", "Ended speech sessions", ["reason"])


metrics = _Metrics()
