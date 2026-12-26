"""PiperSynthesizer: voice selection and failure modes; synthesis when voices are installed."""

from __future__ import annotations

import io
import wave
from pathlib import Path

import pytest

from glitch_ai.speech.tts import PiperSynthesizer, TtsUnavailable

VOICES = Path.home() / ".glitch" / "piper"
NAMES = {"vi": "vi_VN-vais1000-medium", "en": "en_US-lessac-medium"}


def test_unknown_language_falls_back_to_the_default_voice() -> None:
    s = PiperSynthesizer(Path("nowhere"), NAMES)
    assert s.voice_for("vi") == NAMES["vi"]
    assert s.voice_for("ja") == NAMES["en"]
    with pytest.raises(TtsUnavailable):
        PiperSynthesizer(Path("nowhere"), {}).voice_for("vi")


async def test_missing_voice_files_are_unavailable(tmp_path: Path) -> None:
    with pytest.raises(TtsUnavailable):
        await PiperSynthesizer(tmp_path, NAMES).synthesize("xin chào", "vi")


async def test_empty_text_is_rejected(tmp_path: Path) -> None:
    with pytest.raises(ValueError):
        await PiperSynthesizer(tmp_path, NAMES).synthesize("   ", "vi")


@pytest.mark.skipif(not (VOICES / f"{NAMES['vi']}.onnx").is_file(), reason="Piper voices not installed")
async def test_synthesizes_a_vietnamese_wav() -> None:
    sp = await PiperSynthesizer(VOICES, NAMES).synthesize("Nhóm đã chốt dùng PostgreSQL.", "vi")
    with wave.open(io.BytesIO(sp.wav)) as w:
        assert (w.getnchannels(), w.getsampwidth()) == (1, 2)
    assert sp.voice == NAMES["vi"] and 0.5 < sp.seconds < 10
