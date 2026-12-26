"""Shared transcript and caption contracts (AI-10 §5.3 / §6.2, AI-11 §5.3).

One final segment = one utterance of one microphone track. AI-10 delivers it
as a transient caption; AI-11 (when separately consented) persists it with
idempotency (speech_session_id, segment_id, revision). Text never travels on
the general event bus: only on the protected caption channel or an owner API.
"""

from __future__ import annotations

from dataclasses import asdict, dataclass, field
from typing import Any, Literal

SCHEMA_VERSION = 1

TimingQuality = Literal["estimated", "aligned"]


@dataclass(frozen=True)
class Segment:
    speech_session_id: str
    segment_id: str  # allocated before inference, so a retry dedups
    source_track_id: str
    track_epoch: int
    capture_epoch: int
    participant_id: str  # stable user id from the media authority, never the client
    start_ms: int  # monotonic session timeline
    end_ms: int
    language: str
    text: str
    model_ref: str
    policy_ref: str
    revision: int = 1
    is_final: bool = True
    confidence: float | None = None  # never invented: null unless calibrated
    timing_quality: TimingQuality = "estimated"
    schema_version: int = SCHEMA_VERSION

    def to_json(self) -> dict[str, Any]:
        return asdict(self)


@dataclass(frozen=True)
class Translation:
    speech_session_id: str
    segment_id: str
    source_revision: int
    target_locale: str
    capture_epoch: int
    participant_id: str
    start_ms: int
    end_ms: int
    text: str
    model_ref: str
    policy_ref: str
    translation_revision: int = 1
    is_final: bool = True
    glossary_version: int = 0
    quality_flags: list[str] = field(default_factory=list)
    schema_version: int = SCHEMA_VERSION

    def to_json(self) -> dict[str, Any]:
        return asdict(self)
