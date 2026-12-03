"""HTTP clients of the authorities Interpreter asks (no data of its own).

- Messaging and Identity are called **on behalf of the user** with the
  user's verified access token: Messaging stays the only authority on who
  may read a message (community channel permissions and DM participants),
  so Interpreter never re-implements that rule.
- Media (rosters, capture tokens) is the shared `glitch_ai.clients.media`.
"""

from __future__ import annotations

from dataclasses import dataclass

import httpx

from glitch_ai.clients.http import NotFound, Unavailable
from glitch_ai.clients.http import send as _send
from glitch_ai.clients.media import CaptureGrant, MediaInternal, Roster, RosterEntry

__all__ = [
    "CaptureGrant",
    "MediaInternal",
    "Message",
    "MessagingOnBehalf",
    "NotFound",
    "ProfileOnBehalf",
    "Roster",
    "RosterEntry",
    "Unavailable",
]


@dataclass(frozen=True)
class Message:
    id: str
    channel_id: str
    body: str
    version: int
    author_id: str | None
    kind: str


class MessagingOnBehalf:
    def __init__(self, base_url: str, *, timeout_s: float = 4.0) -> None:
        self._http = httpx.AsyncClient(base_url=base_url.rstrip("/"), timeout=timeout_s)

    async def get(self, bearer: str, channel_id: str, message_id: str) -> Message:
        resp = await _send(
            self._http,
            "GET",
            f"/v1/channels/{channel_id}/messages/{message_id}",
            "messaging.get_message",
            headers={"authorization": bearer},
        )
        d = resp.json()
        body = d.get("body")
        if d.get("deleted") or d.get("redacted") or d.get("moderation_state", "VISIBLE") != "VISIBLE":
            raise NotFound("message not visible")
        if not isinstance(body, str) or not body.strip():
            raise NotFound("message has no text")
        return Message(
            id=str(d["id"]),
            channel_id=str(d["channel_id"]),
            body=body,
            version=int(d.get("version") or 1),
            author_id=d.get("author_id"),
            kind=str(d.get("kind") or "TEXT"),
        )

    async def aclose(self) -> None:
        await self._http.aclose()


class ProfileOnBehalf:
    """The caller's own profile language (Identity GET /me)."""

    def __init__(self, base_url: str, *, timeout_s: float = 3.0) -> None:
        self._http = httpx.AsyncClient(base_url=base_url.rstrip("/"), timeout=timeout_s)

    async def locale(self, bearer: str) -> str | None:
        resp = await _send(self._http, "GET", "/me", "identity.me", headers={"authorization": bearer})
        d = resp.json()
        loc = d.get("locale") if isinstance(d, dict) else None
        if loc is None and isinstance(d, dict) and isinstance(d.get("profile"), dict):
            loc = d["profile"].get("locale")
        return str(loc) if loc else None

    async def aclose(self) -> None:
        await self._http.aclose()
