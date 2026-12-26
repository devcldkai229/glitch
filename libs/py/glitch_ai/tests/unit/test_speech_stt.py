"""Shared speech runtime: Meta STT request shape, fallback, language guess."""

from __future__ import annotations

import io
import json
import wave

import httpx
import numpy as np
import pytest
import respx

from glitch_ai.providers.errors import ProviderError, ProviderRateLimited, ProviderUnavailable
from glitch_ai.speech.languages import guess
from glitch_ai.speech.stt import FallbackRecognizer, MetaTranscriber, Transcript, recognizer_from_env, to_wav

BASE = "https://meta.test/v1"
AUDIO = (np.sin(np.linspace(0, 400, 16_000)) * 0.3).astype(np.float32)


def test_wav_is_16k_mono_int16() -> None:
    with wave.open(io.BytesIO(to_wav(AUDIO))) as w:
        assert (w.getnchannels(), w.getsampwidth(), w.getframerate(), w.getnframes()) == (1, 2, 16_000, 16_000)


@respx.mock
async def test_meta_transcribe_multipart_and_language_guess() -> None:
    route = respx.post(f"{BASE}/asr/transcribe").mock(
        return_value=httpx.Response(200, json={"transcript": "Nhóm thống nhất dùng PostgreSQL.", "turns": []})
    )
    rec = MetaTranscriber("k", base_url=BASE)
    tr = await rec.transcribe(AUDIO)
    assert tr is not None and tr.language == "vi" and tr.model_ref == "meta:muse-voice-transcribe-1.0"
    req = route.calls[0].request
    body = req.content
    assert b'"audioEncoding": "WAV"' in body and b"RIFF" in body and b'"Vietnamese"' in body
    assert req.headers["authorization"] == "Bearer k"
    await rec.aclose()


@respx.mock
async def test_meta_silence_and_hallucination_are_none() -> None:
    respx.post(f"{BASE}/asr/transcribe").mock(
        side_effect=[
            httpx.Response(200, json={"transcript": ""}),
            httpx.Response(200, json={"transcript": "Hãy subscribe cho kênh"}),
        ]
    )
    rec = MetaTranscriber("k", base_url=BASE)
    assert await rec.transcribe(AUDIO) is None
    assert await rec.transcribe(AUDIO) is None


@pytest.mark.parametrize(
    ("status", "exc"), [(429, ProviderRateLimited), (503, ProviderUnavailable), (401, ProviderUnavailable)]
)
@respx.mock
async def test_meta_errors(status: int, exc: type[Exception]) -> None:
    respx.post(f"{BASE}/asr/transcribe").mock(return_value=httpx.Response(status))
    with pytest.raises(exc):
        await MetaTranscriber("k", base_url=BASE).transcribe(AUDIO)


class _Rec:
    def __init__(self, name: str, fail: bool = False) -> None:
        self.name, self.fail, self.calls = name, fail, 0

    @property
    def ref(self) -> str:
        return f"{self.name}:m"

    async def transcribe(self, audio: object) -> Transcript | None:
        self.calls += 1
        if self.fail:
            raise ProviderUnavailable("down")
        return Transcript("en", "hello there", 0.0, 0.0, self.ref)

    async def warm(self) -> None:
        return None

    def close(self) -> None:
        return None


async def test_fallback_used_when_primary_fails_and_breaker_opens() -> None:
    primary, local = _Rec("meta", fail=True), _Rec("faster-whisper")
    rec = FallbackRecognizer(primary, local)
    for _ in range(8):
        tr = await rec.transcribe(AUDIO)
        assert tr is not None and tr.model_ref == "faster-whisper:m"
    assert primary.calls < 8  # breaker opened: no more calls to the failing primary


async def test_no_fallback_raises() -> None:
    with pytest.raises(ProviderError):
        await FallbackRecognizer(_Rec("meta", fail=True), None).transcribe(AUDIO)


def test_recognizer_from_env() -> None:
    local = _Rec("faster-whisper")
    assert recognizer_from_env(local, {}) is local  # type: ignore[arg-type]
    assert (
        recognizer_from_env(local, {"AI_ALLOW_PAID_PROVIDERS": "true", "META_API_KEY": "k", "STT_PROVIDER": "local"})
        is local
    )  # type: ignore[arg-type]
    rec = recognizer_from_env(local, {"AI_ALLOW_PAID_PROVIDERS": "true", "META_API_KEY": "k"})  # type: ignore[arg-type]
    assert isinstance(rec, FallbackRecognizer) and rec.ref.startswith("meta:")
    with pytest.raises(ProviderError):
        recognizer_from_env(local, {"STT_PROVIDER": "meta"})  # type: ignore[arg-type]


@pytest.mark.parametrize(
    ("text", "lang"),
    [
        ("Nhóm thống nhất dùng PostgreSQL", "vi"),
        ("toi nghi la minh nen di thoi", "vi"),
        ("Raid tonight at 8pm, bring potions", "en"),
        ("", "en"),
        ("OK", "en"),
    ],
)
def test_guess(text: str, lang: str) -> None:
    assert guess(text) == lang


def test_request_json_is_valid() -> None:
    rec = MetaTranscriber("k", base_url=BASE)
    assert json.loads(rec._request)["languageBias"] == ["Vietnamese", "English"]
