"""Translation output checks (AI-10 §6.1). The original stays canonical;
a flagged translation is still shown, with its flags, next to the original."""

from __future__ import annotations

import re

MAX_SOURCE_CHARS = 4000

_CONTROL = re.compile(r"[\x00-\x08\x0b\x0c\x0e-\x1f\x7f]")
_NUMBER = re.compile(r"\d+(?:[.,]\d+)*")
_MENTION = re.compile(r"<@[0-9a-fA-F-]{36}>")
_URL = re.compile(r"https?://\S+")


def sanitize(text: str) -> str:
    return _CONTROL.sub("", text).strip()


def _digits(text: str) -> list[str]:
    return sorted(re.sub(r"[.,]", "", n) for n in _NUMBER.findall(text))


def quality_flags(source: str, translated: str) -> list[str]:
    flags: list[str] = []
    if _digits(source) != _digits(translated):
        flags.append("NUMBER_MISMATCH")
    if sorted(_MENTION.findall(source)) != sorted(_MENTION.findall(translated)):
        flags.append("MENTION_MISMATCH")
    if sorted(_URL.findall(source)) != sorted(_URL.findall(translated)):
        flags.append("LINK_MISMATCH")
    s, t = len(source.strip()), len(translated.strip())
    if s >= 20 and (t < s * 0.25 or t > s * 4):
        flags.append("LENGTH_RATIO")
    return flags
