"""Media Control internal API for AI capture services (GL-ADR-062/064).

Voice rosters (who is admitted to a voice room now), the voice channel a
user is connected to, and hidden subscribe-only capture tokens. Called with
the AI service's own internal key; `purpose` names the calling service, and
Media only mints tokens for purposes it knows.
"""

from __future__ import annotations

from dataclasses import dataclass
from typing import Any

import httpx

from glitch_ai.clients.http import send as _send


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

    async def capture_grant(self, channel_id: str, speech_session_id: str, purpose: str) -> CaptureGrant:
        resp = await _send(
            self._http,
            "POST",
            f"/internal/v1/voice/channels/{channel_id}/ai-capture",
            "media.ai_capture",
            json={"speech_session_id": speech_session_id, "purpose": purpose},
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
