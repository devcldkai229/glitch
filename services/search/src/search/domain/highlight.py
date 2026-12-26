"""Highlight markers → segments. The UI renders segments as text nodes, so no
HTML from message content ever reaches the DOM."""

from __future__ import annotations

HL_PRE = "\u0001"
HL_POST = "\u0002"


def segments(highlighted: str) -> list[dict[str, object]]:
    out: list[dict[str, object]] = []
    rest = highlighted
    while rest:
        start = rest.find(HL_PRE)
        if start == -1:
            out.append({"text": rest, "hl": False})
            break
        if start:
            out.append({"text": rest[:start], "hl": False})
        end = rest.find(HL_POST, start + 1)
        if end == -1:
            out.append({"text": rest[start + 1 :], "hl": False})
            break
        out.append({"text": rest[start + 1 : end], "hl": True})
        rest = rest[end + 1 :]
    # A fragment can start or end inside a highlight (a lone post or pre tag);
    # markers are control characters and must never reach the UI.
    for s in out:
        s["text"] = str(s["text"]).replace(HL_PRE, "").replace(HL_POST, "")
    return [s for s in out if s["text"]]


def plain_snippet(text: str, size: int = 160) -> str:
    flat = " ".join(text.split())
    return flat if len(flat) <= size else flat[: size - 1].rstrip() + "…"
