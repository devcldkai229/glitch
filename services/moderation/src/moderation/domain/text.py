"""Text and links as the rules see them. Pure, no I/O."""

from __future__ import annotations

import re
import unicodedata
from urllib.parse import urlsplit

# Zero-width and direction characters people put inside words to slip past filters.
_INVISIBLE = re.compile("[\u00ad\u200b-\u200f\u202a-\u202e\u2060-\u2064\ufeff]")
_SPACE = re.compile(r"\s+")
_URL = re.compile(r"(?i)\bhttps?://[^\s<>\"'`|\\]+")


def normalize(text: str) -> str:
    """Case, width and invisible characters do not matter. Accents do:
    in Vietnamese a word without its accents is another word."""
    return _SPACE.sub(" ", _INVISIBLE.sub("", unicodedata.normalize("NFKC", text))).strip().lower()


def urls(text: str) -> list[str]:
    return [u.rstrip(".,;:!?)]}") for u in _URL.findall(_INVISIBLE.sub("", text))]


def host_of(url: str) -> str:
    """Lower-case host as the browser would resolve it ('' when unreadable)."""
    try:
        return (urlsplit(url).hostname or "").rstrip(".").lower()
    except ValueError:
        return ""


def has_userinfo(url: str) -> bool:
    """https://discord.com@evil.example opens evil.example."""
    try:
        return "@" in urlsplit(url).netloc
    except ValueError:
        return False
