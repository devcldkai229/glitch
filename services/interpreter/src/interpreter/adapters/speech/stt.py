"""Speech-to-text with faster-whisper, local only (AI-10 §5.2).

One model per worker process, loaded on first use, run in a single worker
thread so the CPU stays bounded no matter how many rooms are captured.
Whisper invents text on silence and noise ("Hãy subscribe cho kênh…"), so
segments with a high no-speech probability or a low log-probability are
dropped, and so are known hallucination phrases.
"""

from __future__ import annotations

import asyncio
import logging
import re
import threading
from concurrent.futures import ThreadPoolExecutor
from dataclasses import dataclass
from typing import Any

import numpy as np
import numpy.typing as npt

from interpreter.domain.languages import SUPPORTED

log = logging.getLogger("interpreter.stt")

_BLOCKLIST = (
    "subscribe cho kênh",
    "hãy subscribe",
    "nhớ subscribe",
    "đăng ký kênh",
    "like và share",
    "cảm ơn các bạn đã xem",
    "hẹn gặp lại các bạn",
    "thanks for watching",
    "thank you for watching",
    "ghiền mì gõ",
    "la la school",
    "amara.org",
)
_ONLY_PUNCT = re.compile(r"^[\W_]+$", re.UNICODE)


@dataclass(frozen=True)
class Transcript:
    language: str
    text: str
    no_speech: float
    avg_logprob: float


def is_hallucination(text: str) -> bool:
    low = text.lower().strip()
    return not low or bool(_ONLY_PUNCT.match(low)) or any(p in low for p in _BLOCKLIST)


class WhisperStt:
    def __init__(self, model: str, *, device: str, compute_type: str, threads: int) -> None:
        self.model_name, self.device, self.compute_type, self.threads = model, device, compute_type, threads
        self._model: Any = None
        self._lock = threading.Lock()
        self._pool = ThreadPoolExecutor(max_workers=1, thread_name_prefix="stt")

    @property
    def ref(self) -> str:
        return f"faster-whisper:{self.model_name}"

    def _load(self) -> Any:
        with self._lock:
            if self._model is None:
                from faster_whisper import WhisperModel  # noqa: PLC0415 - heavy import, only in the worker

                log.info("loading stt model", extra={"model": self.model_name, "device": self.device})
                self._model = WhisperModel(
                    self.model_name, device=self.device, compute_type=self.compute_type, cpu_threads=self.threads
                )
            return self._model

    def _run(self, audio: npt.NDArray[np.float32], language: str | None) -> Transcript | None:
        model = self._load()
        segments, info = model.transcribe(
            audio,
            language=language,
            beam_size=1,
            temperature=0.0,
            condition_on_previous_text=False,
            vad_filter=True,
            no_speech_threshold=0.6,
            log_prob_threshold=-1.0,
        )
        lang = str(info.language)
        if language is None and lang not in SUPPORTED:
            probs = dict(info.all_language_probs or [])
            best = max(SUPPORTED, key=lambda x: probs.get(x, 0.0))
            return self._run(audio, best)
        parts: list[str] = []
        worst_ns, logps = 0.0, []
        for seg in segments:
            if seg.no_speech_prob > 0.6 and seg.avg_logprob < -0.8:
                continue
            if seg.avg_logprob < -1.2:
                continue
            parts.append(seg.text.strip())
            worst_ns = max(worst_ns, float(seg.no_speech_prob))
            logps.append(float(seg.avg_logprob))
        text = " ".join(p for p in parts if p).strip()
        if is_hallucination(text):
            return None
        return Transcript(lang, text, worst_ns, float(np.mean(logps)) if logps else 0.0)

    async def transcribe(self, audio: npt.NDArray[np.float32]) -> Transcript | None:
        return await asyncio.get_running_loop().run_in_executor(self._pool, self._run, audio, None)

    async def warm(self) -> None:
        await asyncio.get_running_loop().run_in_executor(self._pool, self._load)

    def close(self) -> None:
        self._pool.shutdown(wait=False, cancel_futures=True)
