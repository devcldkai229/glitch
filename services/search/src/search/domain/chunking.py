"""Conversation windows (search §3.2): pure, deterministic, no I/O.

Chat lines are short ("ok", "chốt thứ 6 nhé"), so a message alone is a poor
embedding unit. A chunk is a run of consecutive messages in one timeline (the
channel, or one thread) with gaps <= 10 min, <= 30 messages and <= 400 tokens.
Embedding windows instead of messages costs ~5-10x fewer calls and gives the
model context. Deterministic boundaries + a content hash mean an unchanged
window is never embedded twice (FR-071).
"""

from __future__ import annotations

import hashlib
import uuid
from collections.abc import Iterable, Sequence
from dataclasses import dataclass
from datetime import datetime

from glitch_ai.tokens import estimate_tokens

MAX_GAP_S = 600
MAX_MESSAGES = 30
MAX_TOKENS = 400
_NS = uuid.UUID("0b3f6c1e-5f43-4f0e-9a7e-6f1d2c3b4a50")


@dataclass(frozen=True)
class Line:
    message_id: str
    seq: int
    author_id: str | None
    body: str
    created_at: datetime
    thread_root_id: str | None = None


@dataclass(frozen=True)
class Chunk:
    chunk_id: str
    channel_id: str
    thread_root_id: str | None
    seq_from: int
    seq_to: int
    message_ids: tuple[str, ...]
    anchor_message_id: str
    time_from: datetime
    time_to: datetime
    text: str
    content_hash: bytes


def chunk_id(index_name: str, channel_id: str, thread_root_id: str | None, seq_from: int) -> str:
    return str(uuid.uuid5(_NS, f"{index_name}|{channel_id}|{thread_root_id or ''}|{seq_from}"))


def render_line(line: Line) -> str:
    """`[HH:mm] u:abcd: text`: who-said-what without names or PII (names change)."""
    who = (line.author_id or "----")[:4]
    return f"[{line.created_at:%H:%M}] u:{who}: {' '.join(line.body.split())}"


def _flush(index_name: str, channel_id: str, thread: str | None, run: list[tuple[Line, str]]) -> Chunk:
    lines = [r[1] for r in run]
    first, last = run[0][0], run[-1][0]
    header = f"{first.created_at:%Y-%m-%d}"
    text = header + "\n" + "\n".join(lines)
    # Anchor: the longest line, the most likely to carry the content.
    anchor = max(run, key=lambda r: len(r[0].body))[0]
    return Chunk(
        chunk_id=chunk_id(index_name, channel_id, thread, first.seq),
        channel_id=channel_id,
        thread_root_id=thread,
        seq_from=first.seq,
        seq_to=last.seq,
        message_ids=tuple(r[0].message_id for r in run),
        anchor_message_id=anchor.message_id,
        time_from=first.created_at,
        time_to=last.created_at,
        text=text,
        content_hash=hashlib.sha256(text.encode()).digest(),
    )


def build_windows(index_name: str, channel_id: str, lines: Iterable[Line]) -> list[Chunk]:
    """Split visible lines (ascending seq) into windows, one timeline per thread."""
    timelines: dict[str | None, list[Line]] = {}
    for ln in lines:
        if ln.body.strip():
            timelines.setdefault(ln.thread_root_id, []).append(ln)
    out: list[Chunk] = []
    for thread, tl in timelines.items():
        tl.sort(key=lambda x: x.seq)
        run: list[tuple[Line, str]] = []
        tokens = 0
        for ln in tl:
            rendered = render_line(ln)
            cost = estimate_tokens(rendered)
            if run:
                gap = (ln.created_at - run[-1][0].created_at).total_seconds()
                if gap > MAX_GAP_S or len(run) >= MAX_MESSAGES or tokens + cost > MAX_TOKENS:
                    out.append(_flush(index_name, channel_id, thread, run))
                    run, tokens = [], 0
            run.append((ln, rendered))
            tokens += cost
        if run:
            out.append(_flush(index_name, channel_id, thread, run))
    out.sort(key=lambda c: (c.seq_from, c.thread_root_id or ""))
    return out


@dataclass(frozen=True)
class ExistingChunk:
    chunk_id: str
    seq_from: int
    seq_to: int
    content_hash: bytes


@dataclass(frozen=True)
class ChunkPlan:
    upsert: list[Chunk]  # new or changed: embed + write
    keep: list[str]  # unchanged chunk ids: no embedding call
    delete: list[str]  # stale chunk ids


def plan_rebuild(new: Sequence[Chunk], existing: Sequence[ExistingChunk]) -> ChunkPlan:
    by_id = {e.chunk_id: e for e in existing}
    upsert: list[Chunk] = []
    keep: list[str] = []
    for c in new:
        old = by_id.pop(c.chunk_id, None)
        if old is not None and old.content_hash == c.content_hash and old.seq_to == c.seq_to:
            keep.append(c.chunk_id)
        else:
            upsert.append(c)
    return ChunkPlan(upsert=upsert, keep=keep, delete=list(by_id))
