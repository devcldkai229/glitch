"""Load benchmark for Voice Memory (AI-11 §14): 1, 3, 5 … concurrent rooms.

Two phases, both against the configured providers (Meta first, local fallback):

* speech: every room plays a WAV as fixed-length utterances in real time and
  each utterance goes through the STT chain when it ends, the way the worker
  does it. Measures lag (utterance end -> text), real-time factor, provider
  share, failures and the STT cost at the list price.
* analysis: N meetings are staged at once from a transcript script on N
  distinct channels (no STT) and the running worker analyses and finalizes
  them. Measures capture end -> READY. The sessions are then deleted (the
  worker purges them).

LiveKit is not in the loop (capture and VAD are measured by AI-10's harness);
this isolates what grows with the number of rooms: STT and LLM calls.
"""

from __future__ import annotations

import asyncio
import random
import statistics
import time
from dataclasses import dataclass, field
from typing import Any

import numpy as np

from glitch_ai.speech.stt import SpeechRecognizer
from voice_memory.adapters.postgres.store import Store
from voice_memory.config import Settings
from voice_memory.domain.session import Status

SAMPLE_RATE = 16000
STT_USD_PER_HOUR = 0.18  # Meta muse-voice-transcribe-1.0 list price (GL-ADR-063)
FINAL = {Status.READY, Status.PARTIAL, Status.FAILED}


@dataclass
class SpeechLevel:
    rooms: int
    lags: list[float] = field(default_factory=list)
    stt_seconds: float = 0.0
    audio_seconds: float = 0.0
    providers: dict[str, int] = field(default_factory=dict)
    failures: int = 0

    def summary(self) -> dict[str, Any]:
        lags = sorted(self.lags)
        q = statistics.quantiles(lags, n=20, method="inclusive") if len(lags) >= 2 else lags * 19 or [0.0] * 19
        return {
            "rooms": self.rooms,
            "utterances": len(lags) + self.failures,
            "failures": self.failures,
            "lag_p50_s": round(statistics.median(lags), 2) if lags else None,
            "lag_p95_s": round(q[18], 2) if lags else None,
            "lag_max_s": round(lags[-1], 2) if lags else None,
            "rtf": round(self.stt_seconds / self.audio_seconds, 3) if self.audio_seconds else None,
            "providers": self.providers,
            "audio_min": round(self.audio_seconds / 60, 2),
            "stt_cost_usd": round(self.audio_seconds / 3600 * STT_USD_PER_HOUR, 4),
        }


def utterances(audio: np.ndarray, seconds: float, count: int) -> list[np.ndarray]:
    """`count` clips of `seconds`, cycling through the source audio."""
    n = int(seconds * SAMPLE_RATE)
    if len(audio) < n:
        raise SystemExit("the WAV is shorter than one utterance")
    starts = [(k * n) % (len(audio) - n + 1) for k in range(count)]
    return [audio[s : s + n] for s in starts]


async def _room(stt: SpeechRecognizer, clips: list[np.ndarray], level: SpeechLevel, lock: asyncio.Lock) -> None:
    await asyncio.sleep(random.uniform(0, 1.0))  # noqa: S311 - jitter so rooms do not start in lockstep
    t0 = time.monotonic()
    spoken = 0.0
    for clip in clips:
        spoken += len(clip) / SAMPLE_RATE
        await asyncio.sleep(max(0.0, t0 + spoken - time.monotonic()))  # the utterance ends now
        ended = time.monotonic()
        try:
            tr = await stt.transcribe(clip)
        except Exception:
            tr = None
        took = time.monotonic() - ended
        async with lock:
            level.audio_seconds += len(clip) / SAMPLE_RATE
            level.stt_seconds += took
            if tr is None or not tr.text.strip():
                level.failures += 1
                continue
            level.lags.append(took)
            ref = (tr.model_ref or "unknown").split(":")[0]
            level.providers[ref] = level.providers.get(ref, 0) + 1


async def speech_phase(
    stt: SpeechRecognizer, audio: np.ndarray, rooms: list[int], *, utterance_s: float, per_room: int
) -> list[dict[str, Any]]:
    out = []
    for n in rooms:
        level, lock = SpeechLevel(n), asyncio.Lock()
        clips = utterances(audio, utterance_s, per_room)
        await asyncio.gather(*(_room(stt, clips, level, lock) for _ in range(n)))
        out.append(level.summary())
    return out


async def analysis_phase(
    store: Store,
    settings: Settings,
    *,
    rooms: list[int],
    channels: list[tuple[str, str]],
    users: list[str],
    script: list[dict[str, Any]],
    timeout_s: float = 900,
) -> list[dict[str, Any]]:
    from voice_memory.cli import stage  # noqa: PLC0415 - the CLI owns staging

    text_only = [x for x in script if not x.get("wav")]
    out: list[dict[str, Any]] = []
    for n in rooms:
        if n > len(channels):
            raise SystemExit(f"{n} rooms need {n} channels, got {len(channels)}")
        staged = await asyncio.gather(
            *(
                stage(
                    store,
                    settings,
                    channel=ch,
                    community=cm,
                    users=users,
                    title=f"bench {n}x #{k + 1}",
                    script=text_only,
                    wavs={},
                )
                for k, (ch, cm) in enumerate(channels[:n])
            )
        )
        started = time.monotonic()
        pending = {str(r["session_id"]) for r in staged}
        done: dict[str, tuple[str, float]] = {}
        while pending and time.monotonic() - started < timeout_s:
            await asyncio.sleep(3)
            for sid in list(pending):
                s = await store.get(sid)
                if s is not None and s.status in FINAL:
                    done[sid] = (s.status.value, time.monotonic() - started)
                    pending.discard(sid)
        times = sorted(t for _, t in done.values())
        out.append(
            {
                "rooms": n,
                "ready": sum(1 for st, _ in done.values() if st == "READY"),
                "partial": sum(1 for st, _ in done.values() if st == "PARTIAL"),
                "failed": sum(1 for st, _ in done.values() if st == "FAILED"),
                "timed_out": len(pending),
                "finalize_p50_s": round(statistics.median(times), 1) if times else None,
                "finalize_max_s": round(times[-1], 1) if times else None,
            }
        )
        for r in staged:  # clean up: the worker purges DELETING sessions
            s = await store.get(str(r["session_id"]))
            if s is not None and s.status not in (Status.DELETING, Status.DELETED):
                await store.move(s, Status.DELETING)
    return out
