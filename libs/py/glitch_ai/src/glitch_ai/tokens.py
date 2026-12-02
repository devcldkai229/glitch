"""Cheap token estimation for budgets and prompt packing.

Exact tokenizers differ per model; a conservative estimate is enough to keep
prompts under a budget. Vietnamese with diacritics tokenizes denser than
English, so count per word and per character and take the larger.
"""

from __future__ import annotations

import math


def estimate_tokens(text: str) -> int:
    if not text:
        return 0
    by_chars = len(text) / 3.2
    by_words = len(text.split()) * 1.4
    return max(1, math.ceil(max(by_chars, by_words)))


def truncate_to_tokens(text: str, max_tokens: int) -> str:
    """Cut `text` so estimate_tokens(result) <= max_tokens, at a word boundary when possible."""
    if max_tokens <= 0:
        return ""
    if estimate_tokens(text) <= max_tokens:
        return text
    lo, hi = 0, len(text)
    while lo < hi:
        mid = (lo + hi + 1) // 2
        if estimate_tokens(text[:mid]) <= max_tokens:
            lo = mid
        else:
            hi = mid - 1
    cut = text[:lo]
    space = cut.rfind(" ")
    if space > lo * 0.6:
        cut = cut[:space]
    return cut.rstrip() + "…"
