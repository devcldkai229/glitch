"""Outbound clients the Q&A service owns.

- Search `POST /internal/v1/retrieve`: evidence for the asker. Search applies
  both ACL layers for `user_id` and the AI consent of each channel.
- Messaging bot-messages (MESSAGING_BOT_KEY, never the read key): public
  GLITCH Assistant replies, idempotent on client_message_id = suggestion id.
- Redis `rt:user:{asker}`: the private "qa.suggestion" event Realtime delivers
  to the asker's sockets only.
"""

from __future__ import annotations

import json
import logging
from dataclasses import dataclass
from datetime import UTC, datetime
from typing import Any

import httpx
from redis.asyncio import Redis

from glitch_ai.clients.errors import AuthorityUnavailable
from glitch_ai.clients.http import send
from glitch_ai.ids import uuid7

log = logging.getLogger("qa.clients")


@dataclass(frozen=True)
class Evidence:
    ref: str  # E1.. assigned by the caller
    channel_id: str
    message_ids: tuple[str, ...]
    anchor_message_id: str | None
    text: str
    score: float


class SearchRetrieve:
    def __init__(self, base_url: str, internal_key: str, *, timeout_s: float = 6.0) -> None:
        self.enabled = bool(internal_key)
        self._http = httpx.AsyncClient(
            base_url=base_url.rstrip("/"), timeout=timeout_s, headers={"X-Glitch-Internal-Key": internal_key}
        )

    async def retrieve(
        self, user_id: str, community_id: str, query: str, *, channel_ids: list[str], k: int = 6
    ) -> list[Evidence]:
        if not self.enabled or not channel_ids:
            return []
        body: dict[str, Any] = {
            "user_id": user_id,
            "community_id": community_id,
            "query": query[:500],
            "k": k,
            "channel_ids": channel_ids[:500],
        }
        resp = await send(self._http, "POST", "/internal/v1/retrieve", "search.retrieve", json=body)
        d = resp.json()
        if not d.get("ai_enabled", True):
            return []
        out: list[Evidence] = []
        for e in d.get("evidence") or []:
            out.append(
                Evidence(
                    ref="",
                    channel_id=str(e.get("channel_id")),
                    message_ids=tuple(str(m) for m in e.get("message_ids") or []),
                    anchor_message_id=_opt(e.get("anchor_message_id")),
                    text=str(e.get("text") or "")[:1200],
                    score=float(e.get("score") or 0.0),
                )
            )
        return out

    async def aclose(self) -> None:
        await self._http.aclose()


def _opt(v: Any) -> str | None:
    return str(v) if v else None


class BotRejected(Exception):
    """Messaging refused the bot message (target gone, hidden or not a community channel)."""


@dataclass(frozen=True)
class PostedBotMessage:
    id: str
    replayed: bool


class BotMessages:
    def __init__(self, base_url: str, bot_key: str, *, timeout_s: float = 5.0) -> None:
        if not bot_key:
            raise ValueError("MESSAGING_BOT_KEY is required")
        self._http = httpx.AsyncClient(
            base_url=base_url.rstrip("/"), timeout=timeout_s, headers={"X-Glitch-Internal-Key": bot_key}
        )

    async def post(self, *, channel_id: str, reply_to_id: str, client_message_id: str, body: str) -> PostedBotMessage:
        try:
            r = await self._http.post(
                "/internal/v1/bot-messages",
                json={
                    "channel_id": channel_id,
                    "reply_to_id": reply_to_id,
                    "client_message_id": client_message_id,
                    "body": body,
                },
            )
        except httpx.HTTPError as e:
            raise AuthorityUnavailable("messaging unreachable") from e
        if r.status_code in (200, 201):
            d = r.json()
            return PostedBotMessage(id=str(d["id"]), replayed=bool(d.get("replayed")))
        if r.status_code in (400, 404, 409):
            raise BotRejected(f"messaging http {r.status_code}")
        raise AuthorityUnavailable(f"messaging http {r.status_code}")

    async def retract(self, channel_id: str, message_id: str) -> bool:
        """True when tombstoned now or already gone (404 is idempotent success)."""
        try:
            r = await self._http.delete(f"/internal/v1/channels/{channel_id}/bot-messages/{message_id}")
        except httpx.HTTPError as e:
            raise AuthorityUnavailable("messaging unreachable") from e
        if r.status_code in (204, 404):
            return True
        raise AuthorityUnavailable(f"messaging http {r.status_code}")

    async def aclose(self) -> None:
        await self._http.aclose()


class RealtimePublisher:
    """Best effort: the asker can always reload the suggestion (API #3)."""

    def __init__(self, redis: Redis) -> None:
        self._redis = redis

    async def suggestion(self, asker_id: str, channel_id: str, community_id: str, payload: dict[str, Any]) -> None:
        envelope = {
            "event_id": str(uuid7()),
            "event_type": "qa.suggestion",
            "schema_version": 1,
            "community_id": community_id,
            "channel_id": channel_id,
            "occurred_at": datetime.now(UTC).isoformat(),
            "payload": payload,
        }
        try:
            await self._redis.publish(f"rt:user:{asker_id}", json.dumps(envelope, ensure_ascii=False))
        except Exception:
            log.warning("realtime publish failed")
