"""Capture worker (AI-10 §5): claims sessions with a fenced lease, follows the
room and the consent rule, and turns audio into captions.

Per session:
    LiveKit mic tracks (GRANTED users only) -> VAD -> STT (one shared thread)
      -> final segment on `orig` -> translated into each language a listener
         asked for (same language = passthrough) -> `{lang}` stream.

Fail-safe rules:
- lost lease (fence moved) -> stop at once, publish nothing more;
- a segment whose capture epoch is no longer current is dropped (someone
  joined without consent or withdrew while it was being transcribed);
- STT queue full -> the utterance is dropped and counted as a gap, never
  delayed without bound;
- translation unavailable -> the original is delivered with a flag.
"""

from __future__ import annotations

import asyncio
import contextlib
import logging
import os
import socket
import time
from datetime import UTC, datetime

from glitch_ai.ids import uuid7
from glitch_ai.speech.capture import Heard, RoomCapture
from glitch_ai.speech.contract import Segment, Translation
from glitch_ai.speech.stt import SpeechRecognizer
from interpreter.adapters.outbound.clients import MediaInternal, NotFound
from interpreter.adapters.postgres.store import SessionRow, SessionStore
from interpreter.adapters.speech.bus import CaptionBus
from interpreter.application.sessions import Sessions
from interpreter.application.translator import PROMPT_VERSION, TranslationUnavailable, Translator
from interpreter.domain.session import CAPTURING, LIVE, Decision, Status
from interpreter.metrics import metrics

log = logging.getLogger("interpreter.worker")

LEASE_S = 15
TICK_S = 2.0
RENEW_EVERY_S = 5.0
POLICY_EVERY_S = 30.0
MAX_CONNECT_FAILURES = 5
QUEUE_MAX = 8
CAPTION_PROFILE = "interpreter.translate.caption"


class SessionRunner:
    def __init__(
        self,
        s: SessionRow,
        *,
        sessions: Sessions,
        store: SessionStore,
        media: MediaInternal,
        bus: CaptionBus,
        stt: SpeechRecognizer,
        translator: Translator,
    ) -> None:
        self.s = s
        self.fence = s.lease_fence
        self._sessions, self._store, self._media, self._bus = sessions, store, media, bus
        self._stt, self._translator = stt, translator
        self._capture: RoomCapture | None = None
        self._queue: asyncio.Queue[Heard] = asyncio.Queue(maxsize=QUEUE_MAX)
        self._t0 = (s.started_at or datetime.now(UTC)).timestamp()
        self._failures = 0
        self._langs_seen: set[str] = set()

    # ---- audio in ---------------------------------------------------------
    async def _heard(self, h: Heard) -> None:
        try:
            self._queue.put_nowait(h)
        except asyncio.QueueFull:
            metrics.gaps.labels("QUEUE_FULL").inc(h.utterance.end_s - h.utterance.start_s)

    async def _process(self) -> None:
        while True:
            h = await self._queue.get()
            try:
                await self._caption(h)
            except Exception:
                log.warning("caption failed", extra={"session_id": self.s.id}, exc_info=True)
                metrics.gaps.labels("STT_ERROR").inc(h.utterance.end_s - h.utterance.start_s)

    def _current(self, h: Heard) -> bool:
        return self.s.status in CAPTURING and h.capture_epoch == self.s.capture_epoch

    async def _caption(self, h: Heard) -> None:
        dur = h.utterance.end_s - h.utterance.start_s
        if not self._current(h):
            metrics.gaps.labels("EPOCH_STALE").inc(dur)
            return
        segment_id = uuid7()  # allocated before inference (AI-11 dedups on it)
        t = time.perf_counter()
        tr = await self._stt.transcribe(h.utterance.audio)
        metrics.stt_seconds.observe(time.perf_counter() - t)
        if tr is None:
            metrics.gaps.labels("NO_SPEECH").inc(dur)
            return
        if not self._current(h):  # consent changed while we were transcribing
            metrics.gaps.labels("EPOCH_STALE").inc(dur)
            return
        seg = Segment(
            speech_session_id=self.s.id,
            segment_id=segment_id,
            source_track_id=h.track_sid,
            track_epoch=h.track_epoch,
            capture_epoch=h.capture_epoch,
            participant_id=h.user_id,
            start_ms=h.session_start_ms,
            end_ms=h.session_start_ms + int(dur * 1000),
            language=tr.language,
            text=tr.text,
            model_ref=tr.model_ref or self._stt.ref,
            policy_ref=f"interpreter/v{self.s.policy_version}",
        )
        await self._bus.publish(self.s.id, None, {"type": "segment", **seg.to_json()})
        metrics.final_lag.observe(max(0.0, time.time() - h.wall_end))
        metrics.delivery.labels("original", "ok").inc()
        langs = await self._bus.wanted(self.s.id)
        self._langs_seen.update(langs)
        await asyncio.gather(*(self._translate(seg, lang) for lang in langs))

    async def _translate(self, seg: Segment, lang: str) -> None:
        started = time.perf_counter()
        flags: list[str] = []
        model = ""
        if lang == seg.language:
            text, outcome = seg.text, "same_language"
        else:
            try:
                t = await self._translator.translate(seg.text, lang, profile=CAPTION_PROFILE, purpose="caption")
                text, flags, model = t.text, t.flags, t.model
                outcome = "same_language" if t.same_language else ("flagged" if flags else "ok")
            except TranslationUnavailable:
                text, flags, outcome = seg.text, ["TRANSLATION_UNAVAILABLE"], "unavailable"
        metrics.translations.labels("caption", outcome).inc()
        metrics.translation_seconds.labels("caption").observe(time.perf_counter() - started)
        if self.s.status not in CAPTURING or seg.capture_epoch != self.s.capture_epoch:
            return
        tr = Translation(
            speech_session_id=seg.speech_session_id,
            segment_id=seg.segment_id,
            source_revision=seg.revision,
            target_locale=lang,
            capture_epoch=seg.capture_epoch,
            participant_id=seg.participant_id,
            start_ms=seg.start_ms,
            end_ms=seg.end_ms,
            text=text,
            model_ref=model or "passthrough",
            policy_ref=f"interpreter/v{self.s.policy_version}/{PROMPT_VERSION}",
            quality_flags=flags,
        )
        await self._bus.publish(
            self.s.id,
            lang,
            {"type": "translation", "source_language": seg.language, "original": seg.text, **tr.to_json()},
        )
        metrics.delivery.labels("translated", outcome).inc()

    # ---- control loop -------------------------------------------------------
    async def _granted(self) -> frozenset[str]:
        return frozenset(u for u, (d, _) in (await self._store.decisions(self.s.id)).items() if d == Decision.GRANTED)

    async def _connect(self) -> bool:
        try:
            grant = await self._media.capture_grant(self.s.channel_id, self.s.id, "interpreter")
            capture = RoomCapture(self._heard, session_t0=self._t0)
            await capture.connect(grant.url, grant.token)
        except NotFound:
            await self._sessions.end(self.s, "ROOM_EMPTY", fence=self.fence)
            return False
        except Exception:
            self._failures += 1
            log.warning(
                "capture connect failed", extra={"session_id": self.s.id, "failures": self._failures}, exc_info=True
            )
            return False
        self._capture = capture
        self._failures = 0
        return True

    async def _move(self, status: Status, *, end_reason: str | None = None) -> None:
        moved = await self._store.move(self.s, status, end_reason=end_reason, fence=self.fence)
        if moved is not None:
            self.s = moved

    async def _step(self) -> None:
        s = self.s
        if s.status == Status.STOPPING:
            self.s = await self._sessions.end(s, "STOPPED", fence=self.fence)
            return
        if s.status in (Status.STARTING, Status.ACTIVE, Status.DEGRADED):
            if self._capture is None or self._capture.disconnected.is_set():
                if self._capture is not None:
                    await self._capture.close()
                    self._capture = None
                    if s.status == Status.ACTIVE:
                        await self._move(Status.DEGRADED)
                if not await self._connect():
                    if self._failures >= MAX_CONNECT_FAILURES:
                        await self._move(Status.FAILED, end_reason="CAPTURE_FAILED")
                    elif self.s.status == Status.ACTIVE:
                        await self._move(Status.DEGRADED)
                    return
            if self.s.status in (Status.STARTING, Status.DEGRADED):
                await self._move(Status.ACTIVE)
        if self._capture is not None:
            allowed = await self._granted() if self.s.status in CAPTURING else frozenset()
            self._capture.set_policy(allowed, self.s.capture_epoch)

    async def run(self, stop: asyncio.Event) -> None:
        processor = asyncio.create_task(self._process())
        last_renew = last_policy = 0.0
        metrics.active_sessions.labels("claimed").inc()
        try:
            while not stop.is_set():
                now = time.monotonic()
                if now - last_renew >= RENEW_EVERY_S:
                    renewed = await self._store.renew(self.s.id, self.fence, lease_s=LEASE_S)
                    if renewed is None:
                        log.info("lease lost", extra={"session_id": self.s.id})
                        self.s = await self._store.get(self.s.id) or self.s
                        return
                    self.s, last_renew = renewed, now
                if now - last_policy >= POLICY_EVERY_S:
                    last_policy = now
                    if not await self._sessions.ai_allowed(self.s.community_id, self.s.channel_id):
                        self.s = await self._sessions.end(self.s, "POLICY_DISABLED", fence=self.fence)
                prev = self.s
                self.s = await self._sessions.reconcile(self.s, fence=self.fence)
                if self.s.status not in LIVE:
                    return
                await self._step()
                if self.s.status not in LIVE:
                    return
                if prev.status != self.s.status:
                    log.info("session step", extra={"session_id": self.s.id, "status": self.s.status.value})
                with contextlib.suppress(TimeoutError):
                    await asyncio.wait_for(stop.wait(), timeout=TICK_S)
        finally:
            metrics.active_sessions.labels("claimed").dec()
            processor.cancel()
            with contextlib.suppress(asyncio.CancelledError):
                await processor
            if self._capture is not None:
                await self._capture.close()
            if self.s.status not in LIVE:
                with contextlib.suppress(Exception):
                    await self._bus.drop(self.s.id, sorted(self._langs_seen))
            else:
                with contextlib.suppress(Exception):
                    await self._store.release(self.s.id, self.fence)


class Worker:
    def __init__(
        self,
        *,
        sessions: Sessions,
        store: SessionStore,
        media: MediaInternal,
        bus: CaptionBus,
        stt: SpeechRecognizer,
        translator: Translator,
        max_sessions: int,
    ) -> None:
        self._sessions, self._store, self._media, self._bus = sessions, store, media, bus
        self._stt, self._translator = stt, translator
        self._max = max_sessions
        self.worker_id = f"{socket.gethostname()}:{os.getpid()}:{uuid7()[-8:]}"
        self._running: dict[str, asyncio.Task[None]] = {}

    async def run(self, stop: asyncio.Event) -> None:
        last_housekeeping = 0.0
        log.info("interpreter worker started", extra={"worker_id": self.worker_id, "max_sessions": self._max})
        while not stop.is_set():
            try:
                for sid, task in list(self._running.items()):
                    if task.done():
                        self._running.pop(sid)
                free = self._max - len(self._running)
                for s in await self._store.claim(self.worker_id, lease_s=LEASE_S, limit=free):
                    if s.id in self._running:
                        continue
                    runner = SessionRunner(
                        s,
                        sessions=self._sessions,
                        store=self._store,
                        media=self._media,
                        bus=self._bus,
                        stt=self._stt,
                        translator=self._translator,
                    )
                    self._running[s.id] = asyncio.create_task(runner.run(stop))
                    log.info("session claimed", extra={"session_id": s.id, "fence": s.lease_fence})
                if time.monotonic() - last_housekeeping >= 5.0:
                    last_housekeeping = time.monotonic()
                    await self._sessions.housekeeping()
            except Exception:
                log.warning("worker loop failed", exc_info=True)
            with contextlib.suppress(TimeoutError):
                await asyncio.wait_for(stop.wait(), timeout=TICK_S)
        for task in self._running.values():
            task.cancel()
        await asyncio.gather(*self._running.values(), return_exceptions=True)
