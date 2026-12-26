"""Voice Memory metrics (GL-ADR-061: bounded labels only, never ids or text).

Speech metrics share their names with AI-10 (`speech_*`) and are told apart
by the `service` label Prometheus adds per job.
"""

from __future__ import annotations

from prometheus_client import Counter, Gauge, Histogram


class _Metrics:
    def __init__(self) -> None:
        self.active_sessions = Gauge("speech_active_sessions", "Sessions held by this worker", ["status"])
        self.final_lag = Histogram(
            "speech_final_lag_seconds",
            "End of utterance to durable final segment",
            buckets=(0.25, 0.5, 1, 1.5, 2, 3, 5, 8, 13),
        )
        self.stt_seconds = Histogram(
            "speech_stt_seconds", "Speech-to-text time per utterance", buckets=(0.1, 0.25, 0.5, 1, 2, 4, 8)
        )
        self.gaps = Counter("speech_gap_seconds_total", "Audio not transcribed, by reason (bounded)", ["reason"])
        self.consent = Counter("speech_consent_decisions_total", "Consent decisions", ["decision"])
        self.segments = Counter("voice_memory_segments_total", "Final segments stored", ["outcome"])
        self.window_lag = Histogram(
            "voice_memory_window_lag_seconds",
            "Window sealed to its analysis finished",
            buckets=(1, 2, 5, 10, 20, 30, 60, 120, 300, 600),
        )
        self.windows = Counter("voice_memory_windows_total", "Analysis windows by outcome", ["outcome"])
        self.evidence_rejected = Counter(
            "voice_memory_evidence_validation_failures_total",
            "Model candidates dropped by the evidence check",
            ["reason"],
        )
        self.finalize_seconds = Histogram(
            "voice_memory_finalize_duration_seconds",
            "Capture end to report ready",
            buckets=(1, 5, 10, 30, 60, 120, 300, 600),
        )
        self.sessions_total = Counter("voice_memory_sessions_total", "Finished sessions by outcome", ["outcome"])
        self.ended = Counter("voice_memory_capture_ended_total", "Capture ends by reason", ["reason"])
        self.asks = Counter(
            "voice_memory_asks_total", "Ask / catch-up answers by kind and outcome", ["kind", "outcome"]
        )
        self.purges = Counter("voice_memory_purges_total", "Purges by outcome", ["outcome"])
        self.outbox = Counter("voice_memory_outbox_total", "Outbox relay by outcome", ["outcome"])
        self.tts = Counter(
            "voice_memory_tts_total", "Spoken briefings by language and outcome", ["language", "outcome"]
        )
        self.tts_seconds = Histogram(
            "voice_memory_tts_seconds", "Briefing text to WAV", buckets=(0.1, 0.25, 0.5, 1, 2, 4, 8)
        )
        self.outbox_pending = Gauge("voice_memory_outbox_pending", "Unpublished outbox rows")


metrics = _Metrics()
