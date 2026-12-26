"""Catch-up rules in plain code (AI-5 §1, §3.1): shared segments, unread
ranges, personal ranking, citation checks. No I/O, no model calls."""

from __future__ import annotations

import hashlib
import math
import re
from collections.abc import Iterable, Mapping, Sequence
from dataclasses import dataclass, field
from typing import Any

from glitch_ai.clients.messaging import MessageRow

SEGMENT_SIZE = 50
# Below this many unread messages there is nothing worth a model call.
MIN_UNREAD = 15
# One channel never contributes more than this many unread messages (the rest
# is older than anyone reads in a catch-up).
MAX_LOOKBACK = 300
# Items given to the composer.
MAX_ITEMS = 12
MAX_HIGHLIGHTS = 3
MAX_FOR_YOU = 5
# A cached digest whose sources were deleted beyond this share is rebuilt.
REBUILD_DROP_SHARE = 0.3

ITEM_KINDS = ("decision", "announcement", "question", "event", "discussion")
FEEDBACK_REASONS = ("INACCURATE", "MISSED_IMPORTANT", "TOO_LONG", "NOT_USEFUL")
LANGUAGES = ("vi", "en")

MENTION_RE = re.compile(r"<@([0-9a-fA-F-]{36})>")


def segment_no(seq: int) -> int:
    return (seq - 1) // SEGMENT_SIZE


def segment_bounds(no: int) -> tuple[int, int]:
    """First and last seq of a segment (inclusive)."""
    return no * SEGMENT_SIZE + 1, (no + 1) * SEGMENT_SIZE


def is_closed(no: int, last_seq: int) -> bool:
    return last_seq >= segment_bounds(no)[1]


@dataclass(frozen=True)
class UnreadRange:
    channel_id: str
    after_seq: int  # last read (exclusive)
    to_seq: int  # newest (inclusive)

    @property
    def count(self) -> int:
        return max(0, self.to_seq - self.after_seq)

    def segments(self) -> list[int]:
        if self.count == 0:
            return []
        return list(range(segment_no(self.after_seq + 1), segment_no(self.to_seq) + 1))


def unread_ranges(states: Iterable[tuple[str, int, int]]) -> list[UnreadRange]:
    """(channel, last_seq, last_read_seq) -> ranges, lookback capped, newest first."""
    out = []
    for channel_id, last_seq, last_read in states:
        if last_seq <= last_read:
            continue
        out.append(UnreadRange(channel_id, max(last_read, last_seq - MAX_LOOKBACK), last_seq))
    return sorted(out, key=lambda r: (-r.count, r.channel_id))


def ranges_hash(ranges: Sequence[UnreadRange]) -> bytes:
    key = "|".join(f"{r.channel_id}:{r.after_seq}:{r.to_seq}" for r in sorted(ranges, key=lambda r: r.channel_id))
    return hashlib.sha256(key.encode()).digest()


def source_hash(rows: Sequence[MessageRow]) -> bytes:
    key = "|".join(f"{r.id}:{r.content_revision}:{int(r.visible)}" for r in rows)
    return hashlib.sha256(key.encode()).digest()


def build_meta(rows: Sequence[MessageRow], reply_authors: Mapping[str, str | None]) -> dict[str, Any]:
    """Ranking signals per message, by code (AI-5 §3.1): who is mentioned,
    whom it replies to, thread activity, pins, authors, seq."""
    seq: dict[str, int] = {}
    authors: dict[str, str] = {}
    mentions: dict[str, list[str]] = {}
    reply_to: dict[str, str] = {}
    threads: dict[str, int] = {}
    pinned: list[str] = []
    reactions: dict[str, int] = {}
    for r in rows:
        seq[r.id] = r.seq
        if r.author_id:
            authors[r.id] = r.author_id
        if r.thread_root_id:
            threads[r.thread_root_id] = threads.get(r.thread_root_id, 0) + 1
        if not r.visible:
            continue
        found = sorted({m.lower() for m in MENTION_RE.findall(r.body or "")})
        if found:
            mentions[r.id] = found
        target = reply_authors.get(r.reply_to_id or "") if r.reply_to_id else None
        if target:
            reply_to[r.id] = target
        if r.pinned:
            pinned.append(r.id)
        if r.reactions:
            reactions[r.id] = r.reactions
    return {
        "seq": seq,
        "authors": authors,
        "mentions": mentions,
        "reply_to": reply_to,
        "threads": threads,
        "pinned": pinned,
        "reactions": reactions,
    }


@dataclass
class Item:
    """One summarised point of a segment, with the messages it rests on."""

    channel_id: str
    kind: str
    text: str
    message_ids: list[str]
    ref: str = ""
    score: float = 0.0
    for_me: bool = False


def score_item(item: Item, meta: Mapping[str, Any], user_id: str, *, announcement: bool) -> tuple[float, bool]:
    """Deterministic personal score (AI-5 §3.1). Author role is not
    available from Messaging and counts as zero; reactions are the counts when
    the segment was summarised."""
    ids = item.message_ids
    mentions = meta.get("mentions", {})
    reply_to = meta.get("reply_to", {})
    authors = meta.get("authors", {})
    threads = meta.get("threads", {})
    pinned = set(meta.get("pinned", []))
    mentions_me = any(user_id in mentions.get(m, ()) for m in ids)
    reply_to_me = any(reply_to.get(m) == user_id for m in ids)
    reactions = sum(meta.get("reactions", {}).get(m, 0) for m in ids)
    thread_activity = sum(threads.get(m, 0) for m in ids)
    mine = bool(ids) and all(authors.get(m) == user_id for m in ids)
    score = (
        3.0 * announcement
        + 2.5 * mentions_me
        + 1.5 * reply_to_me
        + 1.0 * math.log1p(reactions)
        + 1.0 * math.log1p(thread_activity)
        + 0.5 * any(m in pinned for m in ids)
        - 1.0 * mine
        + (0.3 if item.kind in ("decision", "announcement", "event") else 0.0)
    )
    return score, (mentions_me or reply_to_me) and not mine


def rank(items: list[Item], limit: int = MAX_ITEMS) -> list[Item]:
    """Top items by score (stable), then numbered S1..Sn for the composer."""
    top = sorted(items, key=lambda i: -i.score)[:limit]
    for n, it in enumerate(top, start=1):
        it.ref = f"S{n}"
    return top


@dataclass
class Digest:
    highlights: list[dict[str, Any]] = field(default_factory=list)
    for_you: list[dict[str, Any]] = field(default_factory=list)
    channels: list[dict[str, Any]] = field(default_factory=list)
    dropped_refs: int = 0


def _refs(entry: Mapping[str, Any], by_ref: Mapping[str, Item]) -> list[Item] | None:
    refs = entry.get("refs")
    if not isinstance(refs, list) or not refs:
        return None
    items = [by_ref.get(str(r)) for r in refs]
    if any(i is None for i in items):
        return None
    return [i for i in items if i is not None]


def _text(v: Any, limit: int) -> str:
    return str(v or "").strip()[:limit]


def apply_compose(parsed: Mapping[str, Any], items: Sequence[Item]) -> Digest:
    """Maps the composer's S# refs to message ids. An entry with no ref, or
    with any ref that was not in the input, is dropped (§3.1)."""
    by_ref = {i.ref: i for i in items}
    out = Digest()
    for h in parsed.get("highlights") or []:
        got = _refs(h, by_ref) if isinstance(h, dict) else None
        title = _text(h.get("title"), 160) if isinstance(h, dict) else ""
        if not got or not title:
            out.dropped_refs += 1
            continue
        if len(out.highlights) < MAX_HIGHLIGHTS:
            out.highlights.append(_entry(title, got, why=_text(h.get("why"), 200)))
    for f in parsed.get("for_you") or []:
        got = _refs(f, by_ref) if isinstance(f, dict) else None
        text = _text(f.get("text"), 240) if isinstance(f, dict) else ""
        if not got or not text:
            out.dropped_refs += 1
            continue
        if len(out.for_you) < MAX_FOR_YOU:
            out.for_you.append(_entry(text, got))
    bullets: dict[str, list[dict[str, Any]]] = {}
    for ch in parsed.get("channels") or []:
        for b in (ch.get("bullets") or []) if isinstance(ch, dict) else []:
            got = _refs(b, by_ref) if isinstance(b, dict) else None
            text = _text(b.get("text"), 240) if isinstance(b, dict) else ""
            # The channel comes from the cited items, never from the model.
            if not got or not text or len({i.channel_id for i in got}) != 1:
                out.dropped_refs += 1
                continue
            bullets.setdefault(got[0].channel_id, []).append({"text": text, "message_ids": _ids(got)})
    out.channels = [{"channel_id": c, "bullets": b[:5]} for c, b in bullets.items()]
    return out


def _ids(items: Sequence[Item]) -> list[str]:
    return list(dict.fromkeys(m for i in items for m in i.message_ids))


def _entry(text: str, items: Sequence[Item], *, why: str | None = None) -> dict[str, Any]:
    e: dict[str, Any] = {"title" if why is not None else "text": text, "message_ids": _ids(items)}
    if why is not None:
        e["why"] = why
    channels = {i.channel_id for i in items}
    e["channel_id"] = channels.pop() if len(channels) == 1 else None
    return e


def fallback_digest(items: Sequence[Item]) -> Digest:
    """No model: the top items as written by the segment summaries."""
    out = Digest()
    for it in items[:MAX_HIGHLIGHTS]:
        out.highlights.append(_entry(it.text[:160], [it], why=""))
    for it in [i for i in items if i.for_me][:MAX_FOR_YOU]:
        out.for_you.append(_entry(it.text[:240], [it]))
    bullets: dict[str, list[dict[str, Any]]] = {}
    for it in items:
        bullets.setdefault(it.channel_id, []).append({"text": it.text[:240], "message_ids": list(it.message_ids)})
    out.channels = [{"channel_id": c, "bullets": b[:5]} for c, b in bullets.items()]
    return out


def segment_items(parsed: Mapping[str, Any], refs: Mapping[str, str], channel_id: str) -> tuple[list[Item], bool]:
    """Segment model output -> items whose M# refs all exist (the rest dropped)."""
    if parsed.get("quiet") is True:
        return [], True
    out: list[Item] = []
    for raw in parsed.get("items") or []:
        if not isinstance(raw, dict):
            continue
        ids = [refs.get(str(r)) for r in raw.get("refs") or []]
        text = _text(raw.get("text"), 300)
        kind = str(raw.get("kind") or "discussion")
        if not ids or any(i is None for i in ids) or not text:
            continue
        out.append(
            Item(
                channel_id=channel_id,
                kind=kind if kind in ITEM_KINDS else "discussion",
                text=text,
                message_ids=list(dict.fromkeys(i for i in ids if i)),
            )
        )
    return out[:8], not out


def filter_payload(payload: dict[str, Any], readable: set[str], gone: set[str]) -> tuple[dict[str, Any], float]:
    """Serving-time check (§4): drop entries of channels no longer readable or
    resting on a deleted/hidden message. Returns the payload and the share of
    entries dropped."""
    total = dropped = 0

    def keep(e: Mapping[str, Any]) -> bool:
        nonlocal total, dropped
        total += 1
        ids = e.get("message_ids") or []
        ch = e.get("channel_id")
        ok = bool(ids) and not any(m in gone for m in ids) and (ch is None or ch in readable)
        if not ok:
            dropped += 1
        return ok

    out = dict(payload)
    out["highlights"] = [h for h in payload.get("highlights", []) if keep(h)]
    out["for_you"] = [f for f in payload.get("for_you", []) if keep(f)]
    chans = []
    for c in payload.get("channels", []):
        if c.get("channel_id") not in readable:
            total += len(c.get("bullets", []))
            dropped += len(c.get("bullets", []))
            continue
        bullets = [b for b in c.get("bullets", []) if keep({**b, "channel_id": c["channel_id"]})]
        if bullets:
            chans.append({**c, "bullets": bullets})
    out["channels"] = chans
    out["covered"] = [r for r in payload.get("covered", []) if r.get("channel_id") in readable]
    return out, (dropped / total if total else 0.0)


def cited_ids(payload: Mapping[str, Any]) -> list[str]:
    ids: list[str] = []
    for key in ("highlights", "for_you"):
        for e in payload.get(key, []):
            ids.extend(e.get("message_ids") or [])
    for c in payload.get("channels", []):
        for b in c.get("bullets", []):
            ids.extend(b.get("message_ids") or [])
    return list(dict.fromkeys(ids))


SEGMENT_SCHEMA: dict[str, Any] = {
    "type": "object",
    "properties": {
        "quiet": {"type": "boolean"},
        "items": {
            "type": "array",
            "maxItems": 8,
            "items": {
                "type": "object",
                "properties": {
                    "kind": {"type": "string", "enum": list(ITEM_KINDS)},
                    "text": {"type": "string"},
                    "refs": {"type": "array", "items": {"type": "string"}},
                },
                "required": ["kind", "text", "refs"],
            },
        },
    },
    "required": ["quiet", "items"],
}

_REFS = {"type": "array", "items": {"type": "string"}}
COMPOSE_SCHEMA: dict[str, Any] = {
    "type": "object",
    "properties": {
        "highlights": {
            "type": "array",
            "maxItems": MAX_HIGHLIGHTS,
            "items": {
                "type": "object",
                "properties": {"title": {"type": "string"}, "why": {"type": "string"}, "refs": _REFS},
                "required": ["title", "refs"],
            },
        },
        "for_you": {
            "type": "array",
            "items": {
                "type": "object",
                "properties": {"text": {"type": "string"}, "refs": _REFS},
                "required": ["text", "refs"],
            },
        },
        "channels": {
            "type": "array",
            "items": {
                "type": "object",
                "properties": {
                    "channel_id": {"type": "string"},
                    "bullets": {
                        "type": "array",
                        "items": {
                            "type": "object",
                            "properties": {"text": {"type": "string"}, "refs": _REFS},
                            "required": ["text", "refs"],
                        },
                    },
                },
                "required": ["bullets"],
            },
        },
    },
    "required": ["highlights", "for_you", "channels"],
}
