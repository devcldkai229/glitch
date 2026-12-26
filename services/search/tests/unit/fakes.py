"""In-memory fakes for the search ports (unit tests, no Docker)."""

from __future__ import annotations

from collections.abc import Sequence
from dataclasses import dataclass, field
from typing import Any

from glitch_ai.clients.community import ReadableChannels
from glitch_ai.clients.messaging import MessageRow, RangePage
from search.adapters.es.index import ChunkHit, LexicalHit, MessageFilter
from search.adapters.postgres.store import AuditRecord


@dataclass
class FakeCommunity:
    readable: dict[str, set[str]] = field(default_factory=dict)  # user → channel ids
    ai_enabled: bool = True
    disabled: set[str] = field(default_factory=set)
    revoked: set[str] = field(default_factory=set)  # channels denied at recheck time
    calls: int = 0

    async def readable_channels(self, user_id: str, community_id: str, need: Sequence[str] = ()) -> ReadableChannels:
        self.calls += 1
        return ReadableChannels(
            channel_ids=frozenset(self.readable.get(user_id, set())),
            policy_version=1,
            ttl_ms=5000,
            ai_enabled=self.ai_enabled,
            ai_disabled_channel_ids=frozenset(self.disabled),
        )

    async def allowed_channels(self, user_id: str, channel_ids: Sequence[str], need: Sequence[str] = ()) -> set[str]:
        return {c for c in channel_ids if c in self.readable.get(user_id, set()) and c not in self.revoked}

    async def list_channels(self, community_id: str) -> Any:
        raise NotImplementedError


@dataclass
class FakeMessages:
    rows: dict[str, MessageRow] = field(default_factory=dict)

    def add(
        self,
        mid: str,
        channel: str,
        seq: int,
        body: str,
        *,
        deleted: bool = False,
        moderation: str = "VISIBLE",
        minute: int = 0,
    ) -> MessageRow:
        row = MessageRow(
            id=mid,
            channel_id=channel,
            seq=seq,
            author_id="user-aaaa",
            body=None if deleted else body,
            deleted=deleted,
            moderation_state=moderation,
            created_at=f"2026-11-20T09:{minute:02d}:00+00:00",
        )
        self.rows[mid] = row
        return row

    async def batch_get(self, ids: Sequence[str]) -> dict[str, MessageRow]:
        return {i: self.rows[i] for i in ids if i in self.rows}

    async def range(
        self,
        channel_id: str,
        after_seq: int,
        *,
        before_seq: int | None = None,
        limit: int = 200,
        reactions: bool = False,
    ) -> RangePage:
        items = sorted(
            (r for r in self.rows.values() if r.channel_id == channel_id and r.seq > after_seq), key=lambda r: r.seq
        )
        return RangePage(items=items[:limit], next_after_seq=items[limit - 1].seq if len(items) > limit else None)


@dataclass
class FakeIndex:
    """Lexical = substring match over FakeMessages bodies; no chunks."""

    messages: FakeMessages
    chunks_alias: str = "glitch-chunks"
    knn: list[ChunkHit] = field(default_factory=list)

    async def search_messages(
        self, q: str, f: MessageFilter, *, size: int, search_after: list[Any] | None = None, highlight: bool = True
    ) -> list[LexicalHit]:
        words = q.lower().split()
        hits = []
        for r in sorted(self.messages.rows.values(), key=lambda r: r.seq):
            if r.channel_id not in f.channel_ids or not r.body:
                continue
            if any(w in r.body.lower() for w in words):
                hits.append(
                    LexicalHit(
                        message_id=r.id,
                        channel_id=r.channel_id,
                        seq=r.seq,
                        author_id=r.author_id,
                        created_at=r.created_at,
                        thread_root_id=None,
                        body=r.body,
                        highlight=None,
                        score=1.0,
                        sort=[1.0, r.created_at, r.id],
                    )
                )
        return hits[:size]

    async def knn_chunks(
        self, vector: Sequence[float], community_id: str, channel_ids: Sequence[str], **_: Any
    ) -> list[ChunkHit]:
        return [c for c in self.knn if c.channel_id in channel_ids]

    async def chunks_for_messages(self, community_id: str, message_ids: Sequence[str]) -> dict[str, ChunkHit]:
        return {}


@dataclass
class FakeStore:
    audits: list[AuditRecord] = field(default_factory=list)

    async def record_ask(self, a: AuditRecord) -> None:
        self.audits.append(a)
