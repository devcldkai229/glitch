"""Operator tools (no login; local database and the configured model chain).

    voice-memory-cli replay --script meeting.json --channel <id> --community <id> --users <id>,<id>
    voice-memory-cli status <session_id>
    voice-memory-cli bench --wav speech.wav [--rooms 1,3,5] [--script meeting.json --channels ch:comm,... --users a,b,c]

`replay` stages a recorded meeting as if it had been captured: a session
with every listed user GRANTED and present, the script's lines as final
segments (a line with "wav" is transcribed by the configured STT first),
windows sealed every ANALYSIS_WINDOW_S of script time, then capture ends.
The running worker picks the session up and does what it does for a live
meeting: window analysis, evidence check, merge, report, outbox.

Script: [{"speaker": 0, "start_s": 3.0, "end_s": 7.5, "text": "..."} | {"speaker": 1, "wav": "a.wav", ...}]
"""

from __future__ import annotations

import argparse
import asyncio
import json
import sys
import wave
from pathlib import Path
from typing import Any

import numpy as np

from glitch_ai.ids import uuid7
from glitch_ai.speech.languages import guess
from glitch_ai.speech.stt import SpeechRecognizer, WhisperStt, recognizer_from_env
from voice_memory.adapters.postgres.store import Store, create_pool
from voice_memory.application.analysis import PROMPT_VERSION, digest
from voice_memory.config import Settings, load_dotenv
from voice_memory.domain.session import Decision, Status


def _wav(path: Path) -> np.ndarray:
    with wave.open(str(path), "rb") as w:
        if w.getsampwidth() != 2 or w.getnchannels() != 1 or w.getframerate() != 16000:
            raise SystemExit(f"{path}: WAV must be 16 kHz mono 16-bit")
        pcm = np.frombuffer(w.readframes(w.getnframes()), dtype=np.int16)
    return (pcm.astype(np.float32) / 32768.0).astype(np.float32)


async def stage(
    store: Store,
    settings: Settings,
    *,
    channel: str,
    community: str,
    users: list[str],
    title: str | None,
    script: list[dict[str, Any]],
    wavs: dict[str, np.ndarray],
    stt: SpeechRecognizer | None = None,
) -> dict[str, Any]:
    """Stage a recorded meeting as captured and hand it to the worker (FINALIZING)."""
    own_stt = None
    s, created = await store.create(
        channel_id=channel, community_id=community, room_name="replay", requested_by=users[0], title=title
    )
    if not created:
        raise SystemExit("a live session already exists on this channel")
    held = await store.hold(s.id, "replay", lease_s=1800)
    if held is None:
        raise SystemExit("session vanished")
    s = held
    try:
        for u in users[1:]:
            await store.decide(s.id, u, Decision.GRANTED, s.capture_epoch)
        for st in (Status.STARTING, Status.ACTIVE):
            moved = await store.move(s, st, fence=s.lease_fence)
            if moved is None:
                raise SystemExit("could not start the session")
            s = moved
        await store.sync_presence(s.id, frozenset(users), 0)
        stored = 0
        end_total = 0
        for line in script:
            text = str(line.get("text") or "")
            if line.get("wav"):
                if stt is None:
                    stt = own_stt = recognizer_from_env(
                        WhisperStt("small", device="cpu", compute_type="int8", threads=4)
                    )
                tr = await stt.transcribe(wavs[str(line["wav"])])
                if tr is None:
                    continue
                text = tr.text
            start, end = int(float(line["start_s"]) * 1000), int(float(line["end_s"]) * 1000)
            end_total = max(end_total, end)
            ok = await store.add_segment(
                s.id,
                s.lease_fence,
                segment_id=uuid7(),
                participant_id=users[int(line["speaker"]) % len(users)],
                track_sid=f"replay-{line['speaker']}",
                track_epoch=1,
                capture_epoch=s.capture_epoch,
                start_ms=start,
                end_ms=end,
                language=str(line.get("language") or guess(text)),
                text=text,
                model_ref="replay" if not line.get("wav") else "stt",
            )
            stored += int(ok)
        await store.sync_presence(s.id, frozenset(), end_total + 1000)
        window_ms = settings.window_s * 1000
        seq, start = 1, 0
        while start <= end_total:
            end = start + window_ms
            segs = await store.segments(s.id, from_ms=start, to_ms=end)
            await store.seal_window(
                s.id, seq=seq, start_ms=start, end_ms=end, digest=digest(segs), prompt_version=PROMPT_VERSION
            )
            seq, start = seq + 1, end
        moved = await store.move(s, Status.FINALIZING, end_reason="STOPPED", fence=s.lease_fence)
        await store.release(s.id, s.lease_fence)  # the worker claims it now
        return {"session_id": s.id, "segments": stored, "windows": seq - 1, "finalizing": bool(moved)}
    finally:
        if own_stt is not None:
            own_stt.close()


async def _replay(a: argparse.Namespace, script: list[dict[str, Any]], wavs: dict[str, np.ndarray]) -> None:
    settings = Settings.from_env()
    store = Store(await create_pool(settings.database_url, max_size=2))
    try:
        out = await stage(
            store,
            settings,
            channel=a.channel,
            community=a.community,
            users=[u.strip() for u in a.users.split(",") if u.strip()],
            title=a.title,
            script=script,
            wavs=wavs,
        )
        print(json.dumps(out))
    finally:
        await store.pool.close()


async def _status(session_id: str) -> None:
    settings = Settings.from_env()
    store = Store(await create_pool(settings.database_url, max_size=1))
    try:
        s = await store.get(session_id)
        if s is None:
            raise SystemExit("not found")
        out = {
            "status": s.status.value,
            "end_reason": s.end_reason,
            "windows": [(w.seq, w.status, w.attempts) for w in await store.windows(s.id)],
            "items": [
                {
                    "kind": i.kind.value,
                    "key": i.key,
                    "state": i.state,
                    "statement": i.statement,
                    "assignee": i.assignee_id,
                    "due": i.due_phrase,
                    "evidence": len(i.evidence),
                }
                for i in await store.items(s.id)
            ],
            "report": await store.report(s.id),
        }
        print(json.dumps(out, ensure_ascii=False, indent=1, default=str))
    finally:
        await store.pool.close()


async def _bench(a: argparse.Namespace) -> None:
    from voice_memory.bench import analysis_phase, speech_phase  # noqa: PLC0415

    settings = Settings.from_env()
    rooms = [int(x) for x in a.rooms.split(",")]
    out: dict[str, Any] = {"rooms": rooms, "utterance_s": a.utterance_s, "utterances_per_room": a.utterances}
    stt = recognizer_from_env(WhisperStt("small", device="cpu", compute_type="int8", threads=4))
    try:
        out["speech"] = await speech_phase(
            stt, _wav(Path(a.wav)), rooms, utterance_s=a.utterance_s, per_room=a.utterances
        )
    finally:
        stt.close()
    print(json.dumps({"speech": out["speech"]}, ensure_ascii=False), flush=True)
    if a.script:
        script = json.loads(await asyncio.to_thread(Path(a.script).read_text, encoding="utf8"))
        store = Store(await create_pool(settings.database_url, max_size=4))
        try:
            out["analysis"] = await analysis_phase(
                store,
                settings,
                rooms=rooms,
                channels=[tuple(x.split(":", 1)) for x in a.channels.split(",")],
                users=[u.strip() for u in a.users.split(",") if u.strip()],
                script=script,
            )
        finally:
            await store.pool.close()
    print(json.dumps(out, ensure_ascii=False, indent=1))


def main() -> None:
    load_dotenv()
    if hasattr(sys.stdout, "reconfigure"):
        sys.stdout.reconfigure(encoding="utf-8")
    p = argparse.ArgumentParser(prog="voice-memory-cli")
    sub = p.add_subparsers(dest="cmd", required=True)
    r = sub.add_parser("replay")
    r.add_argument("--script", required=True)
    r.add_argument("--channel", required=True)
    r.add_argument("--community", required=True)
    r.add_argument("--users", required=True, help="comma-separated user ids; script speaker n = n-th user")
    r.add_argument("--title", default=None)
    st = sub.add_parser("status")
    st.add_argument("session_id")
    b = sub.add_parser("bench", help="concurrent-room load benchmark (STT, then analysis)")
    b.add_argument("--wav", required=True, help="16 kHz mono 16-bit speech")
    b.add_argument("--rooms", default="1,3,5")
    b.add_argument("--utterance-s", type=float, default=5.0)
    b.add_argument("--utterances", type=int, default=6, help="per room and level")
    b.add_argument("--script", help="transcript script for the analysis phase (optional)")
    b.add_argument("--channels", default="", help="channel_id:community_id,... one per room")
    b.add_argument("--users", default="")
    a = p.parse_args()
    if a.cmd == "replay":
        script: list[dict[str, Any]] = json.loads(Path(a.script).read_text(encoding="utf8"))
        base = Path(a.script).parent
        wavs = {str(x["wav"]): _wav(base / str(x["wav"])) for x in script if x.get("wav")}
        asyncio.run(_replay(a, script, wavs))
    elif a.cmd == "bench":
        asyncio.run(_bench(a))
    else:
        asyncio.run(_status(a.session_id))
