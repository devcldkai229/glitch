"""Messaging internal read client (batch-get, range). Read key only."""

from __future__ import annotations

from collections.abc import Sequence
from dataclasses import dataclass
from typing import Any, Protocol

import httpx

from glitch_ai.clients.errors import AuthorityUnavailable, InvalidRequest

BATCH_GET_MAX = 100


@dataclass(frozen=True)
class MessageRow:
    """The fields AI services need from a message. `body` is None when deleted."""

    id: str
    channel_id: str
    seq: int
    author_id: str | None
    body: str | None
    deleted: bool
    moderation_state: str
    created_at: str
    kind: str = "TEXT"
    community_id: str | None = None
    thread_root_id: str | None = None
    content_revision: int = 1
    has_attachment: bool = False
    reply_to_id: str | None = None
    pinned: bool = False
    reactions: int = 0

    @property
    def visible(self) -> bool:
        return not self.deleted and self.moderation_state == "VISIBLE" and bool(self.body)


def _reply_to(d: dict[str, Any]) -> str | None:
    """range rows carry reply_to_id; batch-get DTOs carry reply_to:{id,...}."""
    rid = d.get("reply_to_id")
    if rid:
        return str(rid)
    ref = d.get("reply_to")
    if isinstance(ref, dict) and ref.get("id"):
        return str(ref["id"])
    return None


def _reactions(v: Any) -> int:
    """range rows carry a total (when asked); batch-get DTOs carry a list of {emoji, count}."""
    if isinstance(v, list):
        return sum(int(r.get("count") or 0) for r in v if isinstance(r, dict))
    return int(v or 0)


def _row(d: dict[str, Any]) -> MessageRow:
    return MessageRow(
        id=str(d["id"]),
        channel_id=str(d["channel_id"]),
        seq=int(d["seq"]),
        author_id=d.get("author_id"),
        body=d.get("body"),
        deleted=bool(d.get("deleted")),
        moderation_state=str(d.get("moderation_state") or "VISIBLE"),
        created_at=str(d.get("created_at") or ""),
        kind=str(d.get("kind") or "TEXT"),
        community_id=d.get("community_id"),
        thread_root_id=d.get("thread_root_id"),
        content_revision=int(d.get("content_revision") or 1),
        has_attachment=bool(d.get("has_attachment") or d.get("attachments")),
        reply_to_id=_reply_to(d),
        pinned=bool(d.get("pinned") or d.get("pinned_at")),
        reactions=_reactions(d.get("reactions")),
    )


@dataclass(frozen=True)
class RangePage:
    items: list[MessageRow]
    next_after_seq: int | None


class MessageReader(Protocol):
    async def batch_get(self, ids: Sequence[str]) -> dict[str, MessageRow]: ...

    async def range(
        self,
        channel_id: str,
        after_seq: int,
        *,
        before_seq: int | None = None,
        limit: int = 200,
        reactions: bool = False,
    ) -> RangePage: ...


class HttpMessageReader:
    def __init__(self, base_url: str, internal_key: str, *, timeout_s: float = 3.0) -> None:
        if not base_url or not internal_key:
            raise ValueError("messaging URL and internal key are required")
        self._http = httpx.AsyncClient(
            base_url=base_url.rstrip("/"),
            timeout=timeout_s,
            headers={"X-Glitch-Internal-Key": internal_key},
            limits=httpx.Limits(max_connections=32, max_keepalive_connections=32),
        )

    async def _post(self, path: str, body: dict[str, Any]) -> dict[str, Any]:
        try:
            r = await self._http.post(path, json=body)
        except httpx.HTTPError as e:
            raise AuthorityUnavailable("messaging unreachable") from e
        if r.status_code == 400:
            raise InvalidRequest("messaging rejected request")
        if r.status_code != 200:
            raise AuthorityUnavailable(f"messaging http {r.status_code}")
        data: dict[str, Any] = r.json()
        return data

    async def batch_get(self, ids: Sequence[str]) -> dict[str, MessageRow]:
        uniq = list(dict.fromkeys(ids))
        out: dict[str, MessageRow] = {}
        for i in range(0, len(uniq), BATCH_GET_MAX):
            data = await self._post("/internal/v1/messages/batch-get", {"ids": uniq[i : i + BATCH_GET_MAX]})
            for d in data.get("items", []):
                row = _row(d)
                out[row.id] = row
        return out

    async def range(
        self,
        channel_id: str,
        after_seq: int,
        *,
        before_seq: int | None = None,
        limit: int = 200,
        reactions: bool = False,
    ) -> RangePage:
        body: dict[str, Any] = {"channel_id": channel_id, "after_seq": after_seq, "limit": limit}
        if before_seq is not None:
            body["before_seq"] = before_seq
        if reactions:
            body["with_reactions"] = True
        data = await self._post("/internal/v1/messages/range", body)
        nxt = data.get("next_after_seq")
        return RangePage(items=[_row(d) for d in data.get("items", [])], next_after_seq=int(nxt) if nxt else None)

    async def last_seqs(self, channel_ids: Sequence[str]) -> dict[str, int]:
        """channel id -> latest seq (#26); channels without messages are left out."""
        out: dict[str, int] = {}
        uniq = list(dict.fromkeys(channel_ids))
        for i in range(0, len(uniq), 500):
            data = await self._post("/internal/v1/channels/last-seq", {"channel_ids": uniq[i : i + 500]})
            for it in data.get("items", []):
                out[str(it["channel_id"])] = int(it.get("last_seq") or 0)
        return out

    async def aclose(self) -> None:
        await self._http.aclose()
