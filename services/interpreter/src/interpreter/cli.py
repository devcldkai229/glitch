"""Operator self-tests that need no login (the configured model chain: Meta, then local).

    interpreter-cli translate --to vi "See you at 9pm"
    interpreter-cli pipeline --wav sample.wav --to en

`pipeline` runs a 16 kHz mono WAV through the same VAD -> STT -> translate
chain the worker uses, in 10 ms frames as LiveKit delivers them.
"""

from __future__ import annotations

import argparse
import asyncio
import json
import sys
import time
import wave
from pathlib import Path

import numpy as np

from glitch_ai.providers.registry import ProviderRegistry, RegistryConfig
from glitch_ai.speech.languages import require
from glitch_ai.speech.stt import WhisperStt, recognizer_from_env
from glitch_ai.speech.vad import RATE, EnergyVad, Utterance
from interpreter.application.translator import Translator
from interpreter.config import SERVICE_ROOT, load_dotenv


def _registry() -> ProviderRegistry:
    return ProviderRegistry(RegistryConfig.load(SERVICE_ROOT / "config" / "ai-profiles.yaml"))


async def _translate(text: str, target: str) -> None:
    reg = _registry()
    try:
        t0 = time.perf_counter()
        t = await Translator(reg).translate(
            text, require(target), profile="interpreter.translate.message", purpose="cli"
        )
        print(json.dumps({**t.__dict__, "seconds": round(time.perf_counter() - t0, 2)}, ensure_ascii=False))
    finally:
        await reg.aclose()


def _read_wav(path: Path) -> np.ndarray:
    with wave.open(str(path), "rb") as w:
        if w.getsampwidth() != 2:
            raise SystemExit("WAV must be 16-bit PCM")
        rate, channels = w.getframerate(), w.getnchannels()
        pcm = np.frombuffer(w.readframes(w.getnframes()), dtype=np.int16)
    if channels > 1:
        pcm = pcm.reshape(-1, channels).mean(axis=1).astype(np.int16)
    if rate != RATE:  # linear resample, good enough for a self-test
        idx = np.linspace(0, pcm.size - 1, int(pcm.size * RATE / rate))
        pcm = np.interp(idx, np.arange(pcm.size), pcm).astype(np.int16)
    return pcm


async def _pipeline(path: Path, target: str, model: str) -> None:
    pcm = _read_wav(path)
    vad = EnergyVad()
    utterances: list[Utterance] = []
    step = RATE // 100
    for i in range(0, pcm.size, step):
        utterances.extend(vad.feed(pcm[i : i + step]))
    last = vad.flush()
    if last is not None:
        utterances.append(last)
    stt = recognizer_from_env(WhisperStt(model, device="cpu", compute_type="int8", threads=4))
    reg = _registry()
    translator = Translator(reg)
    try:
        for u in utterances:
            t0 = time.perf_counter()
            tr = await stt.transcribe(u.audio)
            stt_s = time.perf_counter() - t0
            row: dict[str, object] = {
                "start_s": round(u.start_s, 2),
                "end_s": round(u.end_s, 2),
                "stt_s": round(stt_s, 2),
            }
            if tr is None:
                row["dropped"] = "no speech / hallucination"
            else:
                row |= {"language": tr.language, "text": tr.text, "stt": tr.model_ref}
                t1 = time.perf_counter()
                t = await translator.translate(
                    tr.text, require(target), profile="interpreter.translate.caption", purpose="cli"
                )
                row |= {"translation": t.text, "flags": t.flags, "translate_s": round(time.perf_counter() - t1, 2)}
            print(json.dumps(row, ensure_ascii=False))
    finally:
        stt.close()
        await reg.aclose()


def main() -> None:
    load_dotenv()
    if hasattr(sys.stdout, "reconfigure"):
        sys.stdout.reconfigure(encoding="utf-8")
    p = argparse.ArgumentParser(prog="interpreter-cli")
    sub = p.add_subparsers(dest="cmd", required=True)
    t = sub.add_parser("translate")
    t.add_argument("--to", required=True)
    t.add_argument("text")
    pl = sub.add_parser("pipeline")
    pl.add_argument("--wav", required=True, type=Path)
    pl.add_argument("--to", required=True)
    pl.add_argument("--model", default="small")
    a = p.parse_args()
    if a.cmd == "translate":
        asyncio.run(_translate(a.text, a.to))
    else:
        asyncio.run(_pipeline(a.wav, a.to, a.model))
