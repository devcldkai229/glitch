"""HTTP clients of the authorities Interpreter asks (no data of its own).

- Messaging and Identity are called **on behalf of the user** with the
  user's verified access token: Messaging stays the only authority on who
  may read a message (community channel permissions and DM participants),
  so Interpreter never re-implements that rule.
- Media is called with Interpreter's internal key for voice rosters and
  AI capture tokens (GL-ADR-062).

Every call has a timeout and carries the trace context. Errors map to three
outcomes: NotFound (also "not allowed": existence is not revealed),
Unavailable (fail closed) and the value.
"""

from __future__ import annotations

from dataclasses import dataclass
from typing import Any

import httpx

from glitch_ai.tracing import client_span, inject


class NotFound(Exception):
    """Missing, deleted or not readable by this user."""


class Unavailable(Exception):
    """The authority did not answer; callers fail closed."""


async def _send(http: httpx.AsyncClient, method: str, url: str, name: str, **kw: Any) -> httpx.Response:
    headers: dict[str, str] = dict(kw.pop("headers", {}) or {})
    with client_span(name, **{"http.request.method": method}) as span:
        inject(headers)
        try:
            resp = await http.request(method, url, headers=headers, **kw)
        except httpx.HTTPError as e:
            raise Unavailable(name) from e
        span.set_attribute("http.response.status_code", resp.status_code)
    if resp.status_code in (401, 403, 404, 410):
        raise NotFound(name)
    if resp.status_code >= 400:
        raise Unavailable(f"{name}: {resp.status_code}")
    return resp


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


@dataclass(frozen=True)
class RosterEntry:
    user_id: str
    identity: str
    state: str


@dataclass(frozen=True)
class Roster:
    room: str
    participants: tuple[RosterEntry, ...]

    @property
    def user_ids(self) -> frozenset[str]:
        return frozenset(p.user_id for p in self.participants)


@dataclass(frozen=True)
class CaptureGrant:
    url: str
    token: str
    room: str
    identity: str
    roster: Roster


def _roster(room: str, items: list[dict[str, Any]]) -> Roster:
    return Roster(
        room=room,
        participants=tuple(
            RosterEntry(
                user_id=str(p["user_id"]), identity=str(p.get("identity") or ""), state=str(p.get("state") or "")
            )
            for p in items
        ),
    )


class MediaInternal:
    def __init__(self, base_url: str, internal_key: str, *, timeout_s: float = 3.0) -> None:
        if not internal_key:
            raise ValueError("MEDIA_INTERNAL_API_KEY is required")
        self._http = httpx.AsyncClient(
            base_url=base_url.rstrip("/"), timeout=timeout_s, headers={"X-Glitch-Internal-Key": internal_key}
        )

    async def voice_channel_of(self, user_id: str) -> str | None:
        resp = await _send(self._http, "GET", f"/internal/v1/voice/users/{user_id}", "media.voice_of_user")
        d = resp.json()
        return str(d["channel_id"]) if d.get("connected") and d.get("channel_id") else None

    async def roster(self, channel_id: str) -> Roster:
        resp = await _send(self._http, "GET", f"/internal/v1/voice/channels/{channel_id}/roster", "media.roster")
        d = resp.json()
        return _roster(str(d.get("room") or ""), list(d.get("participants") or []))

    async def capture_grant(self, channel_id: str, speech_session_id: str) -> CaptureGrant:
        resp = await _send(
            self._http,
            "POST",
            f"/internal/v1/voice/channels/{channel_id}/ai-capture",
            "media.ai_capture",
            json={"speech_session_id": speech_session_id, "purpose": "interpreter"},
        )
        d = resp.json()
        return CaptureGrant(
            url=str(d["url"]),
            token=str(d["token"]),
            room=str(d["room"]),
            identity=str(d["identity"]),
            roster=_roster(str(d["room"]), list(d.get("participants") or [])),
        )

    async def aclose(self) -> None:
        await self._http.aclose()
