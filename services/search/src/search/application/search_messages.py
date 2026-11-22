"""Lexical search (API #1, search §6.1). No AI consent needed, no model call.

ACL pre-filter → one BM25 query (filter context, routing=community) →
hydrate from Messaging → snippet segments. A channel the caller cannot read
yields an empty page, never a 403 (existence is not revealed).
"""

from __future__ import annotations

import base64
import json
from dataclasses import dataclass
from typing import Any

from glitch_ai.clients.messaging import MessageReader
from search.adapters.es.index import EsIndex, MessageFilter
from search.application.acl import Acl
from search.domain.highlight import plain_snippet, segments

MAX_LIMIT = 50
MAX_QUERY_CHARS = 256


class InvalidQuery(ValueError):
    pass


@dataclass(frozen=True)
class SearchInput:
    user_id: str
    community_id: str
    q: str
    channel_id: str | None = None
    author_id: str | None = None
    time_from: str | None = None
    time_to: str | None = None
    has_attachment: bool | None = None
    cursor: str | None = None
    limit: int = 20


def encode_cursor(sort: list[Any]) -> str:
    return base64.urlsafe_b64encode(json.dumps(sort, separators=(",", ":")).encode()).decode().rstrip("=")


def decode_cursor(cursor: str) -> list[Any]:
    try:
        pad = "=" * (-len(cursor) % 4)
        value = json.loads(base64.urlsafe_b64decode(cursor + pad))
    except (ValueError, json.JSONDecodeError) as e:
        raise InvalidQuery("bad cursor") from e
    if not isinstance(value, list) or len(value) != 3:
        raise InvalidQuery("bad cursor")
    return value


class SearchMessages:
    def __init__(self, index: EsIndex, acl: Acl, messages: MessageReader) -> None:
        self.index = index
        self.acl = acl
        self.messages = messages

    async def run(self, inp: SearchInput) -> dict[str, Any]:
        q = " ".join(inp.q.split())
        if not q or len(q) > MAX_QUERY_CHARS:
            raise InvalidQuery("q must be 1-256 characters")
        limit = max(1, min(inp.limit, MAX_LIMIT))
        after = decode_cursor(inp.cursor) if inp.cursor else None

        readable = await self.acl.readable(inp.user_id, inp.community_id)
        channels = set(readable.channel_ids)
        if inp.channel_id is not None:
            channels &= {inp.channel_id}
        if not channels:
            return {"items": [], "next_cursor": None}

        f = MessageFilter(
            community_id=inp.community_id,
            channel_ids=sorted(channels),
            author_id=inp.author_id,
            time_from=inp.time_from,
            time_to=inp.time_to,
            has_attachment=inp.has_attachment,
        )
        hits = await self.index.search_messages(q, f, size=limit + 1, search_after=after)
        more = len(hits) > limit
        hits = hits[:limit]
        rows = await self.messages.batch_get([h.message_id for h in hits]) if hits else {}

        items: list[dict[str, Any]] = []
        for h in hits:
            row = rows.get(h.message_id)
            if row is None or not row.visible or row.channel_id != h.channel_id:
                continue
            fresh = row.body or ""
            if h.highlight and fresh == h.body:
                snippet = segments(h.highlight)
            else:
                # Index lags an edit: show the current text without stale highlights.
                snippet = [{"text": plain_snippet(fresh), "hl": False}]
            items.append(
                {
                    "message_id": h.message_id,
                    "channel_id": h.channel_id,
                    "seq": row.seq,
                    "author_id": row.author_id,
                    "created_at": row.created_at,
                    "thread_root_id": h.thread_root_id,
                    "snippet": snippet,
                    "score": round(h.score, 4),
                }
            )
        next_cursor = encode_cursor(hits[-1].sort) if more and hits else None
        return {"items": items, "next_cursor": next_cursor}
