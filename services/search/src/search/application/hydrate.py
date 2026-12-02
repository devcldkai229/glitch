"""Hydration: rebuild displayed text from Messaging, not from the index.

The index may lag an edit or a delete by a few seconds; content shown to a
user or a model always comes from a fresh batch-get, and anything deleted or
not VISIBLE is dropped.
"""

from __future__ import annotations

from datetime import UTC, datetime

from glitch_ai.clients.messaging import MessageRow
from search.domain.chunking import Line, render_line
from search.domain.highlight import plain_snippet


def parse_time(value: str) -> datetime:
    try:
        dt = datetime.fromisoformat(value)
    except ValueError:
        return datetime.now(UTC)
    return dt if dt.tzinfo else dt.replace(tzinfo=UTC)


def to_line(row: MessageRow) -> Line:
    return Line(
        message_id=row.id,
        seq=row.seq,
        author_id=row.author_id,
        body=row.body or "",
        created_at=parse_time(row.created_at),
        thread_root_id=row.thread_root_id,
    )


def render_rows(rows: list[MessageRow]) -> str:
    rows = sorted(rows, key=lambda r: r.seq)
    return "\n".join(render_line(to_line(r)) for r in rows)


def snippet_of(row: MessageRow, size: int = 200) -> str:
    return plain_snippet(row.body or "", size)
