"""Live interpreter sessions for a voice channel (AI-10 §4, §5).

Who may do what (authorities, never the client):
- Media says who is in the voice room right now (roster) and in which voice
  channel a user is connected.
- Community says whether the user may use the channel and whether the
  community consented to AI there.
- This service owns only the session control plane and the consent receipts.

Requesting a session is the requester's own GRANTED decision. Capture starts
only when every participant in the room granted; anyone declining or
withdrawing ends the session. A newcomer without a decision pauses it.
"""

from __future__ import annotations

import logging
from dataclasses import dataclass
from datetime import UTC, datetime, timedelta
from typing import Any

from glitch_ai.clients.community import CommunityAuthz
from glitch_ai.opsflags import ops_flags
from interpreter.adapters.outbound.clients import MediaInternal, NotFound, Roster
from interpreter.adapters.postgres.store import SessionRow, SessionStore
from interpreter.domain.session import LIVE, Decision, Status, evaluate, reconcile
from interpreter.metrics import metrics

log = logging.getLogger("interpreter.sessions")

AWAIT_CONSENT_TTL = timedelta(minutes=10)
MAX_CAS_RETRIES = 3


class NotInVoice(Exception):
    """NOT_IN_VOICE: the caller is not connected to this voice channel."""


class AccessDenied(Exception):
    """ACCESS_DENIED."""


class AiDisabledHere(Exception):
    """AI_DISABLED: the community did not consent to AI on this channel."""


class SessionGone(Exception):
    """SESSION_NOT_FOUND (or no longer live)."""


@dataclass(frozen=True)
class SessionView:
    session: SessionRow
    roster: Roster
    decisions: dict[str, Decision]
    me: str

    def to_json(self) -> dict[str, Any]:
        s = self.session
        c = evaluate(self.roster.user_ids, self.decisions)
        return {
            "id": s.id,
            "channel_id": s.channel_id,
            "status": s.status.value,
            "end_reason": s.end_reason,
            "requested_by": s.requested_by,
            "capture_epoch": s.capture_epoch,
            "policy_version": s.policy_version,
            "started_at": s.started_at.isoformat() if s.started_at else None,
            "created_at": s.created_at.isoformat(),
            "my_decision": self.decisions[self.me].value if self.me in self.decisions else None,
            "consent": {
                "granted": len(c.granted),
                "missing": len(c.missing),
                "refused": len(c.refused),
                "participants": [
                    {"user_id": u, "decision": self.decisions[u].value if u in self.decisions else None}
                    for u in sorted(self.roster.user_ids)
                ],
            },
            "purposes": ["LIVE_CAPTION", "LIVE_TRANSLATION"],
            "retention": "NONE",
        }


class Sessions:
    def __init__(self, *, store: SessionStore, media: MediaInternal, community: CommunityAuthz) -> None:
        self.store = store
        self.media = media
        self.community = community

    # ---- authority checks ----------------------------------------------
    async def _require_in_voice(self, user_id: str, channel_id: str) -> None:
        if await self.media.voice_channel_of(user_id) != channel_id:
            raise NotInVoice(channel_id)

    async def _community_of(self, user_id: str, channel_id: str) -> str:
        d = await self.community.check(user_id, channel_id, ("VIEW_CHANNEL", "CONNECT_VOICE"))
        if not d.allowed or not d.community_id:
            raise AccessDenied(channel_id)
        return d.community_id

    async def ai_allowed(self, community_id: str, channel_id: str) -> bool:
        if not await ops_flags.allowed("interpreter", community_id, channel_id):
            return False
        directory = await self.community.list_channels(community_id)
        return directory.ai_enabled and channel_id not in directory.ai_disabled_channel_ids

    async def _roster(self, channel_id: str) -> Roster:
        try:
            return await self.media.roster(channel_id)
        except NotFound:
            return Roster(room="", participants=())

    async def _decisions(self, session_id: str) -> dict[str, Decision]:
        return {u: d for u, (d, _at) in (await self.store.decisions(session_id)).items()}

    async def _participant_session(self, user_id: str, session_id: str) -> SessionRow:
        s = await self.store.get(session_id)
        if s is None:
            raise SessionGone(session_id)
        if s.status in LIVE:
            await self._require_in_voice(user_id, s.channel_id)
        elif user_id != s.requested_by:
            raise SessionGone(session_id)  # ended sessions: only the requester sees the outcome
        return s

    # ---- use cases ------------------------------------------------------
    async def request(self, user_id: str, channel_id: str) -> tuple[SessionView, bool]:
        await self._require_in_voice(user_id, channel_id)
        community_id = await self._community_of(user_id, channel_id)
        if not await self.ai_allowed(community_id, channel_id):
            raise AiDisabledHere(channel_id)
        roster = await self._roster(channel_id)
        if user_id not in roster.user_ids:
            raise NotInVoice(channel_id)
        s, created = await self.store.create(
            channel_id=channel_id, community_id=community_id, room_name=roster.room, requested_by=user_id
        )
        if created:
            metrics.consent.labels(Decision.GRANTED.value).inc()
            log.info("speech session requested", extra={"session_id": s.id, "channel_id": channel_id})
        s = await self.reconcile(s, roster)
        return SessionView(s, roster, await self._decisions(s.id), user_id), created

    async def decide(self, user_id: str, session_id: str, decision: Decision) -> SessionView:
        s = await self._participant_session(user_id, session_id)
        if s.status not in LIVE:
            raise SessionGone(session_id)
        roster = await self._roster(s.channel_id)
        if user_id not in roster.user_ids:
            raise NotInVoice(s.channel_id)
        await self.store.decide(s.id, user_id, decision, s.capture_epoch)
        metrics.consent.labels(decision.value).inc()
        log.info("speech consent", extra={"session_id": s.id, "decision": decision.value})
        s = await self.reconcile(s, roster)
        return SessionView(s, roster, await self._decisions(s.id), user_id)

    async def stop(self, user_id: str, session_id: str) -> SessionView:
        """The requester stops the session (others withdraw consent, which also ends it)."""
        s = await self._participant_session(user_id, session_id)
        if user_id != s.requested_by:
            raise AccessDenied(session_id)
        s = await self.end(s, "STOPPED")
        return SessionView(s, await self._roster(s.channel_id), await self._decisions(s.id), user_id)

    async def view(self, user_id: str, session_id: str) -> SessionView:
        s = await self._participant_session(user_id, session_id)
        return SessionView(s, await self._roster(s.channel_id), await self._decisions(s.id), user_id)

    async def by_channel(self, user_id: str, channel_id: str) -> SessionView | None:
        await self._require_in_voice(user_id, channel_id)
        s = await self.store.live_by_channel(channel_id)
        if s is None:
            return None
        return SessionView(s, await self._roster(channel_id), await self._decisions(s.id), user_id)

    async def listener_since(self, user_id: str, session_id: str) -> tuple[SessionRow, datetime]:
        """A caption listener: in the room, session live, and their own GRANTED
        decision (captions start at the later of their grant and now − 30 s)."""
        s = await self._participant_session(user_id, session_id)
        if s.status not in LIVE:
            raise SessionGone(session_id)
        d = (await self.store.decisions(s.id)).get(user_id)
        if d is None or d[0] != Decision.GRANTED:
            raise AccessDenied("consent required")
        return s, d[1]

    # ---- state machine --------------------------------------------------
    async def end(self, s: SessionRow, reason: str, *, fence: int | None = None) -> SessionRow:
        for _ in range(MAX_CAS_RETRIES):
            if s.status not in LIVE:
                return s
            moved = await self.store.move(s, Status.ENDED, end_reason=reason, fence=fence)
            if moved is not None:
                metrics.sessions_ended.labels(reason).inc()
                log.info("speech session ended", extra={"session_id": s.id, "reason": reason})
                return moved
            fresh = await self.store.get(s.id)
            if fresh is None:
                raise SessionGone(s.id)
            s = fresh
        return s

    async def reconcile(self, s: SessionRow, roster: Roster | None = None, *, fence: int | None = None) -> SessionRow:
        """Apply the consent rule to the room as it is now (CAS, retried)."""
        for _ in range(MAX_CAS_RETRIES):
            if s.status not in LIVE:
                return s
            if roster is None:
                roster = await self._roster(s.channel_id)
            if s.status == Status.AWAITING_CONSENT and datetime.now(UTC) - s.created_at > AWAIT_CONSENT_TTL:
                return await self.end(s, "EXPIRED", fence=fence)
            nxt = reconcile(s.status, roster.user_ids, await self._decisions(s.id))
            if nxt is None:
                return s
            if nxt.status == Status.ENDED:
                return await self.end(s, nxt.end_reason or "STOPPED", fence=fence)
            moved = await self.store.move(s, nxt.status, new_epoch=nxt.new_epoch, fence=fence)
            if moved is not None:
                log.info(
                    "speech session moved", extra={"session_id": s.id, "from": s.status.value, "to": moved.status.value}
                )
                return moved
            fresh = await self.store.get(s.id)
            if fresh is None:
                raise SessionGone(s.id)
            s, roster = fresh, None
        return s

    async def housekeeping(self) -> None:
        """Sessions no worker holds (awaiting consent, or with an expired lease)
        still follow the room and the community policy."""
        for s in await self.store.live():
            if s.worker_id is not None and s.lease_expires_at and s.lease_expires_at > datetime.now(UTC):
                continue
            try:
                if not await self.ai_allowed(s.community_id, s.channel_id):
                    await self.end(s, "POLICY_DISABLED")
                    continue
                await self.reconcile(s)
            except Exception:
                log.warning("housekeeping failed", extra={"session_id": s.id}, exc_info=True)
