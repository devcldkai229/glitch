"""Speech-to-text for one utterance (AI-10 §5.2, AI-11 §5.1, GL-ADR-063).

`SpeechRecognizer` is the port; callers never import a vendor SDK.

- `MetaTranscriber`: Meta Model API `POST /v1/asr/transcribe`
  (`muse-voice-transcribe-1.0`), one WAV (16 kHz mono int16) per utterance,
  `languageBias` vi/en. The API returns no language tag, so the language is
  guessed from the text.
- `WhisperStt`: faster-whisper on CPU, loaded on first use (so a process that
  never falls back never pays its RAM), one worker thread.
- `FallbackRecognizer`: Meta first, Whisper when Meta fails or its breaker is
  open. Audio leaves the machine only through the primary.

Whisper invents text on silence and noise ("Hãy subscribe cho kênh…"), so
low-confidence segments and known hallucination phrases are dropped; the
same phrase filter applies to every provider.
"""

from __future__ import annotations

import asyncio
import io
import json
import logging
import re
import threading
import time
import wave
from concurrent.futures import ThreadPoolExecutor
from dataclasses import dataclass
from typing import Any, Protocol

import httpx
import numpy as np
import numpy.typing as npt

from glitch_ai.providers.errors import (
    CircuitOpen,
    ProviderBadResponse,
    ProviderError,
    ProviderRateLimited,
    ProviderTimeout,
    ProviderUnavailable,
)
from glitch_ai.providers.resilience import CircuitBreaker
from glitch_ai.speech.languages import NAMES, SUPPORTED, guess
from glitch_ai.speech.vad import RATE
from glitch_ai.telemetry import metrics

log = logging.getLogger("glitch_ai.stt")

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
    model_ref: str = ""


def is_hallucination(text: str) -> bool:
    low = text.lower().strip()
    return not low or bool(_ONLY_PUNCT.match(low)) or any(p in low for p in _BLOCKLIST)


class SpeechRecognizer(Protocol):
    @property
    def ref(self) -> str: ...

    async def transcribe(self, audio: npt.NDArray[np.float32]) -> Transcript | None: ...

    async def warm(self) -> None: ...

    def close(self) -> None: ...


def to_wav(audio: npt.NDArray[np.float32], rate: int = RATE) -> bytes:
    """float32 -1..1 mono -> RIFF/WAVE 16-bit PCM."""
    pcm = (np.clip(audio, -1.0, 1.0) * 32767.0).astype("<i2").tobytes()
    buf = io.BytesIO()
    with wave.open(buf, "wb") as w:
        w.setnchannels(1)
        w.setsampwidth(2)
        w.setframerate(rate)
        w.writeframes(pcm)
    return buf.getvalue()


class MetaTranscriber:
    """Meta Model API file transcription (≤ 10 min, ≤ 32 MB per request)."""

    def __init__(
        self,
        api_key: str,
        *,
        base_url: str = "https://api.meta.ai/v1",
        model: str = "muse-voice-transcribe-1.0",
        timeout_s: float = 15.0,
        transport: httpx.AsyncBaseTransport | None = None,
    ) -> None:
        if not api_key:
            raise ProviderError("META_API_KEY is empty")
        self.model = model
        self._timeout = timeout_s
        self._http = httpx.AsyncClient(
            base_url=base_url.rstrip("/"),
            headers={"Authorization": f"Bearer {api_key}"},
            timeout=httpx.Timeout(timeout_s, connect=5.0),
            transport=transport,
        )
        self._request = json.dumps(
            {"model": model, "audioEncoding": "WAV", "languageBias": [NAMES[x] for x in SUPPORTED]}
        )

    @property
    def ref(self) -> str:
        return f"meta:{self.model}"

    async def transcribe(self, audio: npt.NDArray[np.float32]) -> Transcript | None:
        if audio.size > RATE * 600:
            raise ProviderBadResponse("meta stt: utterance longer than 10 minutes")
        files: dict[str, tuple[str | None, bytes, str]] = {
            "request": (None, self._request.encode(), "application/json"),
            "audio": ("utterance.wav", to_wav(audio), "audio/wav"),
        }
        try:
            resp = await self._http.post("/asr/transcribe", files=files, headers={"Accept": "application/json"})
        except httpx.TimeoutException as e:
            raise ProviderTimeout("meta stt: timeout") from e
        except httpx.HTTPError as e:
            raise ProviderUnavailable("meta stt: transport error") from e
        if resp.status_code == 429:
            raise ProviderRateLimited("meta stt: rate limited")
        if resp.status_code >= 500 or resp.status_code in (401, 403):
            raise ProviderUnavailable(f"meta stt: http {resp.status_code}")
        if resp.status_code >= 400:
            raise ProviderBadResponse(f"meta stt: http {resp.status_code}")
        try:
            text = str(resp.json().get("transcript") or "").strip()
        except (ValueError, AttributeError) as e:
            raise ProviderBadResponse("meta stt: malformed response") from e
        if is_hallucination(text):
            return None
        return Transcript(guess(text), text, 0.0, 0.0, self.ref)

    async def warm(self) -> None:
        return None

    def close(self) -> None:
        # The client is closed with the loop; nothing blocking to release.
        return None

    async def aclose(self) -> None:
        await self._http.aclose()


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
                from faster_whisper import WhisperModel  # noqa: PLC0415 - heavy import, only in workers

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
        return Transcript(lang, text, worst_ns, float(np.mean(logps)) if logps else 0.0, self.ref)

    async def transcribe(self, audio: npt.NDArray[np.float32]) -> Transcript | None:
        return await asyncio.get_running_loop().run_in_executor(self._pool, self._run, audio, None)

    async def warm(self) -> None:
        await asyncio.get_running_loop().run_in_executor(self._pool, self._load)

    def close(self) -> None:
        self._pool.shutdown(wait=False, cancel_futures=True)


class FallbackRecognizer:
    """Primary (Meta) behind a breaker, then the local fallback (Whisper)."""

    def __init__(self, primary: SpeechRecognizer, fallback: SpeechRecognizer | None, *, task: str = "stt") -> None:
        self._primary, self._fallback, self._task = primary, fallback, task
        self._breaker = CircuitBreaker()

    @property
    def ref(self) -> str:
        return self._primary.ref

    async def _call(self, rec: SpeechRecognizer, audio: npt.NDArray[np.float32]) -> Transcript | None:
        provider = rec.ref.split(":", 1)[0]
        started = time.perf_counter()
        try:
            out = await rec.transcribe(audio)
        except ProviderError:
            metrics.requests.labels(task=self._task, provider=provider, outcome="error").inc()
            raise
        metrics.requests.labels(task=self._task, provider=provider, outcome="ok").inc()
        metrics.latency.labels(task=self._task, provider=provider).observe(time.perf_counter() - started)
        return out

    async def transcribe(self, audio: npt.NDArray[np.float32]) -> Transcript | None:
        try:
            self._breaker.before_call()
        except CircuitOpen:
            if self._fallback is None:
                raise
        else:
            try:
                out = await self._call(self._primary, audio)
            except ProviderError:
                self._breaker.record_failure()
                if self._fallback is None:
                    raise
                log.warning("stt primary failed, using fallback")
            else:
                self._breaker.record_success()
                return out
        fallback = self._fallback
        if fallback is None:
            raise ProviderUnavailable("stt: no recognizer available")
        metrics.fallback.labels(task=self._task).inc()
        return await self._call(fallback, audio)

    async def warm(self) -> None:
        await self._primary.warm()  # the fallback loads lazily, only if needed

    def close(self) -> None:
        self._primary.close()
        if self._fallback is not None:
            self._fallback.close()


def recognizer_from_env(whisper: WhisperStt, env: dict[str, str] | None = None) -> SpeechRecognizer:
    """Meta first with the local Whisper fallback when paid providers are
    allowed and a key is set (`STT_PROVIDER=meta`, the default then);
    `STT_PROVIDER=local` keeps audio on the machine."""
    import os  # noqa: PLC0415

    e = env if env is not None else dict(os.environ)
    paid = e.get("AI_ALLOW_PAID_PROVIDERS", "false").lower() == "true"
    key = e.get("META_API_KEY", "")
    provider = e.get("STT_PROVIDER") or ("meta" if paid and key else "local")
    if provider != "meta":
        return whisper
    if not paid or not key:
        raise ProviderError("STT_PROVIDER=meta needs AI_ALLOW_PAID_PROVIDERS=true and META_API_KEY")
    meta = MetaTranscriber(
        key,
        base_url=e.get("META_BASE_URL") or "https://api.meta.ai/v1",
        model=e.get("META_STT_MODEL") or "muse-voice-transcribe-1.0",
        timeout_s=float(e.get("META_STT_TIMEOUT_S") or 15),
    )
    return FallbackRecognizer(meta, whisper)
