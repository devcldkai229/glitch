"""Voice Memory worker (AI-11 §5): one fenced lease per session covers
capture, analysis, finalization and purge.

Per live session:
    LiveKit mic tracks (MEETING_NOTES GRANTED only) -> VAD -> STT
      -> final segment committed (fenced on lease + capture epoch) before it counts
      -> every `window_s` (+20 s for late segments) a window is sealed
      -> the window is analysed in the background (map -> evidence -> reduce)
Capture end (stop, refusal, empty room, cap, policy, kill switch):
    FINALIZING -> drain, close presence, seal the last window, analyse what
    is left -> report artifact -> READY | PARTIAL (gaps or failed steps) |
    FAILED (nothing captured) -> outbox `voice_memory.report.ready`.
DELETING -> purge every derived row -> DELETED.

Fail-safe rules:
- lost lease (fence moved) -> stop at once; the store refuses fenced writes;
- a segment whose capture epoch is no longer current is dropped (gap);
- STT queue full / STT error -> the utterance is a gap, never delayed without bound;
- nothing is recorded while paused for consent: the pause is a CONSENT_PENDING gap.
"""

from __future__ import annotations

import asyncio
import contextlib
import json
import logging
import os
import socket
import time
from collections.abc import Awaitable
from datetime import UTC, datetime
from typing import TypeVar

from glitch_ai.clients.http import NotFound
from glitch_ai.clients.media import MediaInternal
from glitch_ai.ids import uuid7
from glitch_ai.speech.capture import Heard, RoomCapture
from glitch_ai.speech.languages import guess, normalize
from glitch_ai.speech.stt import SpeechRecognizer
from voice_memory.adapters.outbound.clients import IdentityNames, SnsPublisher
from voice_memory.adapters.postgres.store import OutboxEvent, SessionRow, Store
from voice_memory.application.analysis import PROMPT_VERSION, Analyzer, Speakers, digest
from voice_memory.application.sessions import PURPOSE_MEDIA, Sessions, now_ms
from voice_memory.domain.session import CAPTURING, LIVE, Decision, Status
from voice_memory.metrics import metrics

log = logging.getLogger("voice_memory.worker")

LEASE_S = 20
TICK_S = 2.0
RENEW_EVERY_S = 5.0
POLICY_EVERY_S = 30.0
MAX_CONNECT_FAILURES = 5
QUEUE_MAX = 16
LATE_MS = 20_000
DRAIN_S = 30.0
PARTIAL_GAP_MS = 2_000


T = TypeVar("T")


class LeaseLost(Exception):
    """The session's fence moved: another runner owns it now."""


class SessionRunner:
    def __init__(
        self,
        s: SessionRow,
        *,
        sessions: Sessions,
        store: Store,
        media: MediaInternal,
        names: IdentityNames,
        stt: SpeechRecognizer,
        analyzer: Analyzer,
        window_s: int,
    ) -> None:
        self.s = s
        self.fence = s.lease_fence
        self._sessions, self._store, self._media, self._names = sessions, store, media, names
        self._stt, self._analyzer = stt, analyzer
        self._window_ms = window_s * 1000
        self._capture: RoomCapture | None = None
        self._queue: asyncio.Queue[Heard] = asyncio.Queue(maxsize=QUEUE_MAX)
        self._t0 = s.created_at.timestamp()
        self._failures = 0
        self._paused_at: int | None = None
        self._lost_at: int | None = None
        self._analysis: asyncio.Task[None] | None = None
        self._speakers: Speakers | None = None
        self._speakers_n = -1
        self._sealed_final = False

    # ---- audio in ---------------------------------------------------------
    async def _heard(self, h: Heard) -> None:
        try:
            self._queue.put_nowait(h)
        except asyncio.QueueFull:
            await self._gap(h, "QUEUE_FULL")

    async def _gap(self, h: Heard, reason: str) -> None:
        dur = h.utterance.end_s - h.utterance.start_s
        metrics.gaps.labels(reason).inc(dur)
        with contextlib.suppress(Exception):
            await self._store.add_gap(
                self.s.id,
                start_ms=h.session_start_ms,
                end_ms=h.session_start_ms + int(dur * 1000),
                reason=reason,
                participant_id=h.user_id,
            )

    async def _process(self) -> None:
        while True:
            h = await self._queue.get()
            try:
                await self._segment(h)
            except Exception:
                log.warning("segment failed", extra={"session_id": self.s.id}, exc_info=True)
                await self._gap(h, "STT_ERROR")
            finally:
                self._queue.task_done()

    def _current(self, h: Heard) -> bool:
        return self.s.status in CAPTURING and h.capture_epoch == self.s.capture_epoch

    async def _segment(self, h: Heard) -> None:
        dur = h.utterance.end_s - h.utterance.start_s
        if not self._current(h):
            await self._gap(h, "EPOCH_STALE")
            return
        segment_id = uuid7()  # allocated before inference: a retry dedups
        t = time.perf_counter()
        tr = await self._stt.transcribe(h.utterance.audio)
        metrics.stt_seconds.observe(time.perf_counter() - t)
        if tr is None:
            metrics.segments.labels("no_speech").inc()
            return
        stored = await self._store.add_segment(
            self.s.id,
            self.fence,
            segment_id=segment_id,
            participant_id=h.user_id,
            track_sid=h.track_sid,
            track_epoch=h.track_epoch,
            capture_epoch=h.capture_epoch,
            start_ms=h.session_start_ms,
            end_ms=h.session_start_ms + int(dur * 1000),
            language=normalize(tr.language) or guess(tr.text) or "en",
            text=tr.text[:4000],
            model_ref=tr.model_ref or self._stt.ref,
        )
        if not stored:  # consent or lease changed while transcribing
            await self._gap(h, "EPOCH_STALE")
            return
        metrics.segments.labels("stored").inc()
        metrics.final_lag.observe(max(0.0, time.time() - h.wall_end))

    # ---- capture control ---------------------------------------------------------
    async def _granted(self) -> frozenset[str]:
        return frozenset(u for u, (d, _) in (await self._store.decisions(self.s.id)).items() if d == Decision.GRANTED)

    async def _connect(self) -> bool:
        try:
            grant = await self._media.capture_grant(self.s.channel_id, self.s.id, PURPOSE_MEDIA)
            capture = RoomCapture(self._heard, session_t0=self._t0)
            await capture.connect(grant.url, grant.token)
        except NotFound:
            self.s = await self._sessions.finish(self.s, "ROOM_EMPTY", fence=self.fence)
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

    async def _close_gap(self, attr: str, reason: str) -> None:
        start = getattr(self, attr)
        if start is None:
            return
        setattr(self, attr, None)
        end = now_ms(self.s)
        if end > start:
            metrics.gaps.labels(reason).inc((end - start) / 1000)
            await self._store.add_gap(self.s.id, start_ms=start, end_ms=end, reason=reason)

    async def _live_step(self) -> None:
        s = self.s
        if s.status == Status.PAUSED_CONSENT:
            if self._paused_at is None:
                self._paused_at = now_ms(s)
        else:
            await self._close_gap("_paused_at", "CONSENT_PENDING")
        if s.status in (Status.STARTING, Status.ACTIVE, Status.DEGRADED, Status.PAUSED_CONSENT):
            if self._capture is None or self._capture.disconnected.is_set():
                if self._capture is not None:
                    await self._capture.close()
                    self._capture = None
                    if self._lost_at is None:
                        self._lost_at = now_ms(s)
                    if s.status == Status.ACTIVE:
                        await self._move(Status.DEGRADED)
                if not await self._connect():
                    if self._failures >= MAX_CONNECT_FAILURES:
                        self.s = await self._sessions.finish(self.s, "CAPTURE_FAILED", fence=self.fence)
                    elif self.s.status == Status.ACTIVE:
                        await self._move(Status.DEGRADED)
                    return
                await self._close_gap("_lost_at", "CAPTURE_LOST")
            if self.s.status in (Status.STARTING, Status.DEGRADED):
                await self._move(Status.ACTIVE)
        granted = await self._granted()
        roster = await self._sessions.roster(self.s.channel_id)
        # Presence = in the room with MEETING_NOTES granted (kept through a
        # consent pause: those people were there; nothing is recorded meanwhile).
        await self._store.sync_presence(self.s.id, granted & roster.user_ids, now_ms(self.s))
        if self._capture is not None:
            allowed = granted if self.s.status in CAPTURING else frozenset()
            self._capture.set_policy(allowed, self.s.capture_epoch)
        await self._seal(final=False)

    # ---- windows -------------------------------------------------------------------
    async def _seal(self, *, final: bool) -> None:
        seq, last_end = await self._store.last_window_end(self.s.id)
        end = self._end_ms() if final else now_ms(self.s) - LATE_MS
        if end <= last_end or (not final and end - last_end < self._window_ms):
            return
        segs = await self._store.segments(self.s.id, from_ms=last_end, to_ms=end)
        await self._store.seal_window(
            self.s.id, seq=seq, start_ms=last_end, end_ms=end, digest=digest(segs), prompt_version=PROMPT_VERSION
        )

    def _end_ms(self) -> int:
        if self.s.capture_ended_at is not None:
            return int((self.s.capture_ended_at - self.s.created_at).total_seconds() * 1000) + 1
        return now_ms(self.s)

    async def _speakers_now(self) -> Speakers:
        ids = await self._store.participants(self.s.id)
        if self._speakers is None or len(ids) != self._speakers_n:
            self._speakers = Speakers.build(ids, await self._names.names(ids))
            self._speakers_n = len(ids)
        return self._speakers

    async def _analyse(self) -> None:
        for w in await self._store.runnable_windows(self.s.id):
            if self.s.status in (Status.DELETING, Status.DELETED):
                return
            ok = await self._analyzer.run_window(self.s.id, w, await self._speakers_now())
            if not ok:
                return  # retried later (backoff in the window row)

    def _kick_analysis(self) -> None:
        if self._analysis is None or self._analysis.done():
            if self._analysis is not None and not self._analysis.cancelled() and self._analysis.exception():
                log.warning("analysis task failed", extra={"session_id": self.s.id})
            self._analysis = asyncio.create_task(self._analyse())

    # ---- finalize / purge -------------------------------------------------------------
    async def _finalize_step(self) -> bool:
        """True when the session left FINALIZING."""
        if not self._sealed_final:
            if self._capture is not None:
                await self._capture.close()
                self._capture = None
            with contextlib.suppress(TimeoutError):
                await asyncio.wait_for(self._queue.join(), timeout=DRAIN_S)  # utterances already heard
            await self._close_gap("_paused_at", "CONSENT_PENDING")
            await self._close_gap("_lost_at", "CAPTURE_LOST")
            await self._store.sync_presence(self.s.id, frozenset(), self._end_ms())
            await self._seal(final=True)
            self._sealed_final = True
        windows = await self._store.windows(self.s.id)
        if any(w.status in ("QUEUED", "RUNNING") for w in windows):
            self._kick_analysis()
            return False
        if self._analysis is not None and not self._analysis.done():
            return False
        started = time.perf_counter()
        coverage = await self._store.coverage(self.s.id)
        if coverage["segments"] == 0:
            await self._done(Status.FAILED, end_reason="NO_SPEECH", outcome="no_speech")
            return True
        items = await self._store.items(self.s.id)
        # The report is one long model call: keep the lease alive meanwhile, or a
        # slow provider lets it expire and the session is claimed and redone.
        content, model, model_ok = await self._keep_lease(
            self._analyzer.build_report(self.s.id, windows=windows, items=items, coverage=coverage)
        )
        lost_ms = sum(g["ms"] for r, g in coverage["gaps"].items() if r != "CONSENT_PENDING")
        failed_windows = sum(1 for w in windows if w.status == "FAILED")
        partial = lost_ms >= PARTIAL_GAP_MS or failed_windows > 0 or not model_ok
        content["quality"] = {
            "lost_ms": lost_ms,
            "failed_windows": failed_windows,
            "report_model_ok": model_ok,
        }
        status = Status.PARTIAL if partial else Status.READY
        await self._store.save_artifact(
            self.s.id, status=status.value, content=content, model_ref=model, prompt_version=PROMPT_VERSION
        )
        if content.get("title") and not self.s.title:
            with contextlib.suppress(Exception):
                await self._store.set_title(self.s.id, content["title"])
        await self._done(status, outcome=status.value.lower())
        metrics.finalize_seconds.observe(
            time.perf_counter()
            - started
            + max(0.0, (datetime.now(UTC) - (self.s.capture_ended_at or datetime.now(UTC))).total_seconds())
        )
        return True

    async def _keep_lease(self, work: Awaitable[T]) -> T:
        """Await `work` while renewing this session's lease every RENEW_EVERY_S.
        Raises LeaseLost (and cancels the work) when the fence moved."""
        task = asyncio.ensure_future(work)
        try:
            while True:
                done, _ = await asyncio.wait({task}, timeout=RENEW_EVERY_S)
                if done:
                    return task.result()
                if await self._store.renew(self.s.id, self.fence, lease_s=LEASE_S) is None:
                    raise LeaseLost(self.s.id)
        finally:
            if not task.done():
                task.cancel()
                with contextlib.suppress(asyncio.CancelledError, Exception):
                    await task

    async def _done(self, status: Status, *, outcome: str, end_reason: str | None = None) -> None:
        participants = await self._store.participants(self.s.id)
        event = OutboxEvent(
            "voice_memory.report.ready",
            self.s.community_id,
            self.s.channel_id,
            {
                "session_id": self.s.id,
                "status": status.value,
                "participant_ids": participants,
            },
        )
        moved = await self._store.move(
            self.s, status, end_reason=end_reason, fence=self.fence, events=[event] if participants else []
        )
        if moved is not None:
            self.s = moved
            metrics.sessions_total.labels(outcome).inc()
            log.info("meeting finalized", extra={"session_id": self.s.id, "status": status.value})

    async def _purge(self) -> None:
        try:
            ok = await self._store.purge(self.s.id, self.fence)
        except Exception:
            metrics.purges.labels("error").inc()  # the next claim retries; VoiceMemoryPurgeFailing
            raise
        if ok:
            await self._move(Status.DELETED)
        metrics.purges.labels("ok" if ok else "fenced").inc()
        log.info("meeting purged", extra={"session_id": self.s.id, "ok": ok})

    # ---- loop -----------------------------------------------------------------------------
    async def run(self, stop: asyncio.Event) -> None:
        processor = asyncio.create_task(self._process())
        last_renew = last_policy = 0.0
        metrics.active_sessions.labels("claimed").inc()
        if self.s.status in CAPTURING:  # taken over from a worker whose lease expired
            gap_end = now_ms(self.s)
            with contextlib.suppress(Exception):
                await self._store.add_gap(
                    self.s.id, start_ms=max(0, gap_end - 2 * LEASE_S * 1000), end_ms=gap_end, reason="WORKER_RESTART"
                )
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
                if self.s.status in LIVE:
                    if now - last_policy >= POLICY_EVERY_S:
                        last_policy = now
                        if not await self._sessions.ai_allowed(self.s.community_id, self.s.channel_id):
                            self.s = await self._sessions.finish(self.s, "POLICY_DISABLED", fence=self.fence)
                    self.s = await self._sessions.reconcile(self.s, fence=self.fence)
                    if self.s.status in LIVE:
                        await self._live_step()
                        self._kick_analysis()
                if self.s.status == Status.FINALIZING:
                    try:
                        if await self._finalize_step():
                            return
                    except LeaseLost:
                        log.info("lease lost", extra={"session_id": self.s.id})
                        return
                elif self.s.status == Status.DELETING:
                    await self._purge()
                    return
                elif self.s.status not in LIVE:
                    return
                with contextlib.suppress(TimeoutError):
                    await asyncio.wait_for(stop.wait(), timeout=TICK_S)
        finally:
            metrics.active_sessions.labels("claimed").dec()
            processor.cancel()
            with contextlib.suppress(asyncio.CancelledError):
                await processor
            if self._analysis is not None and not self._analysis.done():
                self._analysis.cancel()
                with contextlib.suppress(asyncio.CancelledError, Exception):
                    await self._analysis
            if self._capture is not None:
                await self._capture.close()
            if self.s.status in LIVE or self.s.status in (Status.FINALIZING, Status.DELETING):
                with contextlib.suppress(Exception):
                    await self._store.release(self.s.id, self.fence)


class OutboxRelay:
    def __init__(self, store: Store, sns: SnsPublisher) -> None:
        self._store, self._sns = store, sns

    async def run_once(self) -> int:
        if not self._sns.enabled:
            return 0
        sent = 0
        for r in await self._store.outbox_batch():
            payload = r["payload"]
            try:
                await self._sns.publish(
                    event_id=str(r["id"]),
                    event_type=r["event_type"],
                    community_id=str(r["community_id"]),
                    channel_id=str(r["channel_id"]),
                    occurred_at=r["created_at"],
                    payload=json.loads(payload) if isinstance(payload, str) else dict(payload),
                    traceparent=r["traceparent"],
                )
            except Exception as e:
                metrics.outbox.labels("retry").inc()
                log.warning("outbox publish failed", extra={"event_type": r["event_type"], "error": type(e).__name__})
                await self._store.outbox_retry(r["id"], 10.0)
                continue
            await self._store.outbox_done(r["id"])
            metrics.outbox.labels("published").inc()
            sent += 1
        metrics.outbox_pending.set(await self._store.outbox_pending())
        return sent


class Worker:
    def __init__(
        self,
        *,
        sessions: Sessions,
        store: Store,
        media: MediaInternal,
        names: IdentityNames,
        stt: SpeechRecognizer,
        analyzer: Analyzer,
        relay: OutboxRelay,
        max_sessions: int,
        window_s: int,
    ) -> None:
        self._sessions, self._store, self._media, self._names = sessions, store, media, names
        self._stt, self._analyzer, self._relay = stt, analyzer, relay
        self._max, self._window_s = max_sessions, window_s
        self.worker_id = f"{socket.gethostname()}:{os.getpid()}:{uuid7()[-8:]}"
        self._running: dict[str, asyncio.Task[None]] = {}

    async def run(self, stop: asyncio.Event) -> None:
        last_housekeeping = 0.0
        log.info("voice memory worker started", extra={"worker_id": self.worker_id, "max_sessions": self._max})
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
                        names=self._names,
                        stt=self._stt,
                        analyzer=self._analyzer,
                        window_s=self._window_s,
                    )
                    self._running[s.id] = asyncio.create_task(runner.run(stop))
                    log.info(
                        "session claimed", extra={"session_id": s.id, "fence": s.lease_fence, "status": s.status.value}
                    )
                if time.monotonic() - last_housekeeping >= 5.0:
                    last_housekeeping = time.monotonic()
                    await self._sessions.housekeeping()
                await self._relay.run_once()
            except Exception:
                log.warning("worker loop failed", exc_info=True)
            with contextlib.suppress(TimeoutError):
                await asyncio.wait_for(stop.wait(), timeout=TICK_S)
        for task in self._running.values():
            task.cancel()
        await asyncio.gather(*self._running.values(), return_exceptions=True)
