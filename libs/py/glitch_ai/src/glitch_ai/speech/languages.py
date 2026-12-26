"""Supported speech/translation languages (AI-10 §1, AI-11: Vietnamese and English).

More languages ship only after their translation quality is measured; the
profile editor offers exactly these two today.
"""

from __future__ import annotations

import re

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


# Letters only Vietnamese uses among vi/en: đ, ă, â, ê, ô, ơ, ư and the tone
# marks on vowels (U+1EA0..U+1EF9 covers the precomposed toned vowels).
_VI = re.compile(r"[đĐăĂâÂêÊôÔơƠưƯÀ-ÃÈ-ÊÌÍÒ-ÕÙÚÝà-ãè-êìíò-õùúýĨĩŨũẠ-ỹ]")
_WORD = re.compile(r"[^\W\d_]+", re.UNICODE)
_VI_PLAIN = frozenset(
    [
        "anh",
        "em",
        "chi",
        "ban",
        "toi",
        "minh",
        "khong",
        "co",
        "la",
        "va",
        "cua",
        "nhe",
        "nha",
        "roi",
        "thi",
        "ma",
        "nhung",
        "duoc",
        "lam",
        "di",
        "den",
        "voi",
        "cho",
        "nay",
        "kia",
    ]
)


def guess(text: str, default: str = "en") -> str:
    """vi or en for a transcript without a language tag (Meta STT returns none).

    Toned or Vietnamese-only letters decide it; unaccented Vietnamese (chat
    style) falls back to common function words. Never raises.
    """
    words = _WORD.findall(text.lower())
    if not words:
        return default
    marked = sum(1 for w in words if _VI.search(w))
    if marked / len(words) >= 0.2:
        return "vi"
    plain = sum(1 for w in words if w in _VI_PLAIN)
    if plain / len(words) >= 0.3:
        return "vi"
    return "en" if marked == 0 else ("vi" if marked >= 2 else default)
