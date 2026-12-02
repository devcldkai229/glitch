"""Supported languages (AI-10 §1: V1 is Vietnamese <-> English).

More languages ship only after their translation quality is measured; the
profile editor offers exactly these two today.
"""

from __future__ import annotations

SUPPORTED = ("vi", "en")
NAMES = {"vi": "Vietnamese", "en": "English"}


class LanguageUnsupported(ValueError):
    """LANGUAGE_UNSUPPORTED."""


def normalize(tag: str | None) -> str | None:
    """'vi-VN' -> 'vi', 'EN' -> 'en'; None for empty or unknown tags."""
    if not tag:
        return None
    base = tag.strip().replace("_", "-").split("-", 1)[0].lower()
    return base if base in SUPPORTED else None


def require(tag: str | None) -> str:
    lang = normalize(tag)
    if lang is None:
        raise LanguageUnsupported(tag or "")
    return lang
