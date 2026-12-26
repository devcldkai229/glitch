"""Hidden, subscribe-only capture of a voice room on the LiveKit SFU
(AI-10 §5.1, AI-11 §5.1, GL-ADR-062/064). Shared by Interpreter and Voice
Memory; each service runs its own capture under its own purpose and consent.

Media mints the token (identity `ai:<purpose>:<session>`, no publish, hidden)
and gives the SFU address on the loopback, so the capture never crosses the
public RTC edge. Only microphone tracks of participants whose consent is
GRANTED are subscribed; everything else is never received. Pausing
unsubscribes every track, so audio of a paused interval never reaches this
process.
"""

from __future__ import annotations

import asyncio
import contextlib
import logging
import time
import uuid
from collections.abc import Awaitable, Callable
from dataclasses import dataclass

import numpy as np
from livekit import rtc

from glitch_ai.speech.vad import RATE, EnergyVad, Utterance

log = logging.getLogger("glitch_ai.capture")


def user_of(identity: str) -> str | None:
    """`u:<uuid>:f:<fence>` (Media voice identity) -> user id; anything else None."""
    if not identity.startswith("u:"):
        return None
    user, sep, _ = identity[2:].partition(":f:")
    if not sep:
        return None
    try:
        return str(uuid.UUID(user))
    except ValueError:
        return None


@dataclass(frozen=True)
class Heard:
    user_id: str
    track_sid: str
    track_epoch: int
    capture_epoch: int
    utterance: Utterance
    wall_end: float  # time.time() at the end of the utterance (lag metric)
    session_start_ms: int  # start on the session timeline


OnUtterance = Callable[[Heard], Awaitable[None]]


class RoomCapture:
    def __init__(self, on_utterance: OnUtterance, *, session_t0: float) -> None:
        self._on = on_utterance
        self._t0 = session_t0
        self._room = rtc.Room()
        self._allowed: frozenset[str] = frozenset()
        self._epoch = 0
        self._tasks: dict[str, asyncio.Task[None]] = {}
        self._track_epochs: dict[str, int] = {}
        self._room.on("track_published", self._on_published)
        self._room.on("track_subscribed", self._on_subscribed)
        self._room.on("track_unsubscribed", self._on_unsubscribed)
        self._room.on("participant_disconnected", self._on_left)
        self.connected = False
        self.disconnected = asyncio.Event()
        self._room.on("disconnected", lambda *_: self.disconnected.set())

    async def connect(self, url: str, token: str) -> None:
        await self._room.connect(url, token, options=rtc.RoomOptions(auto_subscribe=False, connect_timeout=10.0))
        self.connected = True
        self._apply()

    def set_policy(self, allowed: frozenset[str], capture_epoch: int) -> None:
        """Who may be heard, for which capture epoch (empty = paused)."""
        changed = allowed != self._allowed or capture_epoch != self._epoch
        self._allowed, self._epoch = allowed, capture_epoch
        if changed and self.connected:
            self._apply()

    @staticmethod
    def _is_mic(pub: rtc.RemoteTrackPublication) -> bool:
        return pub.kind == rtc.TrackKind.KIND_AUDIO and pub.source == rtc.TrackSource.SOURCE_MICROPHONE

    def _apply(self) -> None:
        for p in self._room.remote_participants.values():
            ok = user_of(p.identity) in self._allowed
            for pub in p.track_publications.values():
                if isinstance(pub, rtc.RemoteTrackPublication) and self._is_mic(pub):
                    pub.set_subscribed(ok)
                    if not ok:
                        self._stop_track(pub.sid)

    def _on_published(self, pub: rtc.RemoteTrackPublication, participant: rtc.RemoteParticipant) -> None:
        if self._is_mic(pub) and user_of(participant.identity) in self._allowed:
            pub.set_subscribed(True)

    def _on_subscribed(
        self, track: rtc.Track, pub: rtc.RemoteTrackPublication, participant: rtc.RemoteParticipant
    ) -> None:
        user = user_of(participant.identity)
        if user is None or user not in self._allowed or not self._is_mic(pub):
            pub.set_subscribed(False)
            return
        self._stop_track(pub.sid)
        self._track_epochs[pub.sid] = self._track_epochs.get(pub.sid, 0) + 1
        self._tasks[pub.sid] = asyncio.create_task(self._pump(track, pub.sid, user, self._track_epochs[pub.sid]))

    def _on_unsubscribed(self, _track: rtc.Track, pub: rtc.RemoteTrackPublication, _p: rtc.RemoteParticipant) -> None:
        self._stop_track(pub.sid)

    def _on_left(self, participant: rtc.RemoteParticipant) -> None:
        for pub in participant.track_publications.values():
            self._stop_track(pub.sid)

    def _stop_track(self, sid: str) -> None:
        task = self._tasks.pop(sid, None)
        if task is not None:
            task.cancel()

    async def _pump(self, track: rtc.Track, sid: str, user: str, track_epoch: int) -> None:
        vad = EnergyVad()
        stream = rtc.AudioStream(track, sample_rate=RATE, num_channels=1)
        track_t0 = time.time()
        epoch_at_start = self._epoch
        try:
            async for ev in stream:
                if user not in self._allowed:
                    vad.reset()
                    continue
                if self._epoch != epoch_at_start:  # roster/consent changed: never mix epochs in one utterance
                    vad.reset()
                    epoch_at_start = self._epoch
                frame = np.frombuffer(ev.frame.data, dtype=np.int16)
                for u in vad.feed(frame):
                    start_ms = int((track_t0 - self._t0 + u.start_s) * 1000)
                    await self._on(
                        Heard(
                            user_id=user,
                            track_sid=sid,
                            track_epoch=track_epoch,
                            capture_epoch=epoch_at_start,
                            utterance=u,
                            wall_end=time.time(),
                            session_start_ms=max(0, start_ms),
                        )
                    )
            last = vad.flush()  # the track ended mid-utterance: keep the tail
            if last is not None and user in self._allowed and self._epoch == epoch_at_start:
                await self._on(
                    Heard(
                        user_id=user,
                        track_sid=sid,
                        track_epoch=track_epoch,
                        capture_epoch=epoch_at_start,
                        utterance=last,
                        wall_end=time.time(),
                        session_start_ms=max(0, int((track_t0 - self._t0 + last.start_s) * 1000)),
                    )
                )
        except asyncio.CancelledError:
            raise
        except Exception:
            log.warning("audio track failed", exc_info=True)
        finally:
            with contextlib.suppress(Exception):
                await stream.aclose()

    async def close(self) -> None:
        for sid in list(self._tasks):
            self._stop_track(sid)
        with contextlib.suppress(Exception):
            await self._room.disconnect()
        self.connected = False
