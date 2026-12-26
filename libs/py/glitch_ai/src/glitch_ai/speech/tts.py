"""Text-to-speech port and the local Piper adapter.

The Meta Model API has no TTS (GL-ADR-063), so speech is synthesized on the
machine with Piper (ONNX voices, CPU, no network at runtime). Voices load
lazily on first use, one per language, and stay loaded. Output is a 16-bit
mono WAV built in memory; nothing is written to disk. Text is never logged.
"""

from __future__ import annotations

import asyncio
import io
import threading
import wave
from dataclasses import dataclass
from pathlib import Path
from typing import Any, Protocol

MAX_CHARS = 4000


class TtsUnavailable(Exception):
    """No voice for the language, the voice files are missing, or Piper is not installed."""


@dataclass(frozen=True)
class Speech:
    wav: bytes
    seconds: float
    voice: str


class SpeechSynthesizer(Protocol):
    async def synthesize(self, text: str, language: str) -> Speech: ...


class PiperSynthesizer:
    """`voices` maps a language code ("vi", "en") to a Piper voice name whose
    `<name>.onnx` and `<name>.onnx.json` live in `voices_dir`."""

    def __init__(self, voices_dir: Path, voices: dict[str, str], *, fallback_language: str = "en") -> None:
        self._dir, self._names, self._fallback = voices_dir, dict(voices), fallback_language
        self._loaded: dict[str, Any] = {}
        self._lock = threading.Lock()

    def voice_for(self, language: str) -> str:
        name = self._names.get(language) or self._names.get(self._fallback)
        if not name:
            raise TtsUnavailable(language)
        return name

    def _voice(self, name: str) -> Any:
        with self._lock:
            if name not in self._loaded:
                model = self._dir / f"{name}.onnx"
                if not model.is_file() or not model.with_suffix(".onnx.json").is_file():
                    raise TtsUnavailable(name)
                try:
                    from piper import PiperVoice  # noqa: PLC0415 - optional extra, loaded on first use
                except ImportError as e:
                    raise TtsUnavailable("piper-tts is not installed") from e
                self._loaded[name] = PiperVoice.load(str(model))
            return self._loaded[name]

    def _run(self, text: str, name: str) -> Speech:
        voice = self._voice(name)
        buf = io.BytesIO()
        with wave.open(buf, "wb") as w:
            voice.synthesize_wav(text, w)
        data = buf.getvalue()
        with wave.open(io.BytesIO(data)) as r:
            seconds = r.getnframes() / float(r.getframerate() or 1)
        return Speech(wav=data, seconds=seconds, voice=name)

    async def synthesize(self, text: str, language: str) -> Speech:
        text = " ".join(text.split())[:MAX_CHARS]
        if not text:
            raise ValueError("empty text")
        return await asyncio.to_thread(self._run, text, self.voice_for(language))
