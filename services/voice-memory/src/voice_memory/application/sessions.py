"""Meeting sessions: control plane, consent and read access (AI-11 §4, §9).

Authorities (never the client):
- Media: who is in the voice room now, and in which voice channel a user is.
- Community: channel permissions and whether the community allows AI there.
- This service: the session, MEETING_NOTES consent receipts, presence
  intervals and the derived memory.

Read access (history policy PRESENT_ONLY, GL-ADR-064):
- every read re-checks VIEW_CHANNEL + READ_HISTORY on the channel;
- a PRIVATE session is readable by a participant only for the time they were
  present (presence intervals); the meeting-wide summary only when they were
  there for (almost) all of it;
- a session published to the CHANNEL is readable in full by any member who
  can read the channel's history;
- the requester and members with MANAGE_CHANNELS may stop, publish and delete.
"""

from __future__ import annotations

import logging
from dataclasses import dataclass
from datetime import UTC, datetime, timedelta
from typing import Any

from glitch_ai.clients.community import READ_NEED, CommunityAuthz
from glitch_ai.clients.http import NotFound
from glitch_ai.clients.media import MediaInternal, Roster
from glitch_ai.opsflags import ops_flags
from voice_memory.adapters.postgres.store import OutboxEvent, SessionConflict, SessionRow, Store
from voice_memory.domain.memory import Interval, covers, visible
from voice_memory.domain.session import (
    DONE,
    LIVE,
    MAX_SESSION_S,
    POLICY_VERSION,
    RETENTION_DAYS,
    Decision,
    Status,
    evaluate,
    reconcile,
)
from voice_memory.metrics import metrics

log = logging.getLogger("voice_memory.sessions")

AWAIT_CONSENT_TTL = timedelta(minutes=10)
MAX_CAS_RETRIES = 3
SUMMARY_SLACK_MS = 60_000
PURPOSE_MEDIA = "voice-memory"


class NotInVoice(Exception):
    """NOT_IN_VOICE: the caller is not connected to this voice channel."""


class AccessDenied(Exception):
    """ACCESS_DENIED."""


class AiDisabledHere(Exception):
    """AI_DISABLED: the community did not consent to AI on this channel."""


class CaptureDisabled(Exception):
    """CAPTURE_DISABLED: the operator kill switch is on (reading still works)."""


class SessionGone(Exception):
    """SESSION_NOT_FOUND (or not visible to this user)."""


class NotReady(Exception):
    """NOT_READY: the session is not in a state that allows this."""


def now_ms(s: SessionRow) -> int:
    """Position of 'now' on the session timeline (t0 = created_at)."""
    return max(0, int((datetime.now(UTC) - s.created_at).total_seconds() * 1000))


@dataclass(frozen=True)
class Access:
    """What one reader may see of one session."""

    session: SessionRow
    user_id: str
    intervals: tuple[Interval, ...] | None  # None = everything (published)
    full: bool  # meeting-wide summary visible
    can_manage: bool

    def sees(self, start_ms: int, end_ms: int) -> bool:
        if self.intervals is None:
            return True
        return visible(start_ms, end_ms, self.intervals, now_ms=now_ms(self.session))


def session_json(s: SessionRow, *, me: str | None = None) -> dict[str, Any]:
    return {
        "id": s.id,
        "channel_id": s.channel_id,
        "community_id": s.community_id,
        "title": s.title,
        "status": s.status.value,
        "end_reason": s.end_reason,
        "requested_by": s.requested_by,
        "visibility": s.visibility,
        "published_at": s.published_at.isoformat() if s.published_at else None,
        "capture_epoch": s.capture_epoch,
        "policy_version": s.policy_version,
        "created_at": s.created_at.isoformat(),
        "started_at": s.started_at.isoformat() if s.started_at else None,
        "capture_ended_at": s.capture_ended_at.isoformat() if s.capture_ended_at else None,
        "finalized_at": s.finalized_at.isoformat() if s.finalized_at else None,
        "retain_until": s.retain_until.isoformat() if s.retain_until else None,
        "is_requester": me == s.requested_by if me else None,
        "purpose": "MEETING_NOTES",
        "retention_days": RETENTION_DAYS,
    }


@dataclass(frozen=True)
class SessionView:
    session: SessionRow
    roster: Roster
    decisions: dict[str, Decision]
    me: str

    def to_json(self) -> dict[str, Any]:
        s = self.session
        out = session_json(s, me=self.me)
        c = evaluate(self.roster.user_ids, self.decisions)
        out["my_decision"] = self.decisions[self.me].value if self.me in self.decisions else None
        out["consent"] = {
            "granted": len(c.granted),
            "missing": len(c.missing),
            "refused": len(c.refused),
            "participants": [
                {"user_id": u, "decision": self.decisions[u].value if u in self.decisions else None}
                for u in sorted(self.roster.user_ids)
            ],
        }
        return out


class Sessions:
    def __init__(self, *, store: Store, media: MediaInternal, community: CommunityAuthz, capture_enabled: bool) -> None:
        self.store = store
        self.media = media
        self.community = community
        self.capture_enabled = capture_enabled

    # ---- authority checks ----------------------------------------------
    async def _require_in_voice(self, user_id: str, channel_id: str) -> None:
        if await self.media.voice_channel_of(user_id) != channel_id:
            raise NotInVoice(channel_id)

    async def _community_of(self, user_id: str, channel_id: str) -> str:
        d = await self.community.check(user_id, channel_id, ("VIEW_CHANNEL", "CONNECT_VOICE"))
        if not d.allowed or not d.community_id:
            raise AccessDenied(channel_id)
        return d.community_id

    async def can_read_channel(self, user_id: str, channel_id: str) -> bool:
        d = await self.community.check(user_id, channel_id, READ_NEED)
        return d.allowed

    async def is_manager(self, user_id: str, channel_id: str) -> bool:
        d = await self.community.check(user_id, channel_id, ("VIEW_CHANNEL", "MANAGE_CHANNELS"))
        return d.allowed

    async def ai_allowed(self, community_id: str, channel_id: str) -> bool:
        if not await ops_flags.allowed("voice_memory", community_id, channel_id):
            return False
        directory = await self.community.list_channels(community_id)
        return directory.ai_enabled and channel_id not in directory.ai_disabled_channel_ids

    async def roster(self, channel_id: str) -> Roster:
        try:
            return await self.media.roster(channel_id)
        except NotFound:
            return Roster(room="", participants=())

    async def _decisions(self, session_id: str) -> dict[str, Decision]:
        return {u: d for u, (d, _at) in (await self.store.decisions(session_id)).items()}

    async def _live_participant(self, user_id: str, session_id: str) -> SessionRow:
        s = await self.store.get(session_id)
        if s is None or s.status not in LIVE:
            raise SessionGone(session_id)
        await self._require_in_voice(user_id, s.channel_id)
        return s

    # ---- control plane ----------------------------------------------------
    async def request(self, user_id: str, channel_id: str, title: str | None) -> tuple[SessionView, bool]:
        if not self.capture_enabled:
            raise CaptureDisabled()
        await self._require_in_voice(user_id, channel_id)
        community_id = await self._community_of(user_id, channel_id)
        if not await self.ai_allowed(community_id, channel_id):
            raise AiDisabledHere(channel_id)
        roster = await self.roster(channel_id)
        if user_id not in roster.user_ids:
            raise NotInVoice(channel_id)
        s, created = await self.store.create(
            channel_id=channel_id,
            community_id=community_id,
            room_name=roster.room,
            requested_by=user_id,
            title=(" ".join(title.split())[:120] or None) if title else None,
        )
        if created:
            metrics.consent.labels(Decision.GRANTED.value).inc()
            log.info("meeting session requested", extra={"session_id": s.id, "channel_id": channel_id})
        s = await self.reconcile(s, roster)
        return SessionView(s, roster, await self._decisions(s.id), user_id), created

    async def decide(self, user_id: str, session_id: str, decision: Decision) -> SessionView:
        s = await self._live_participant(user_id, session_id)
        roster = await self.roster(s.channel_id)
        if user_id not in roster.user_ids:
            raise NotInVoice(s.channel_id)
        if decision == Decision.GRANTED and not self.capture_enabled:
            raise CaptureDisabled()
        await self.store.decide(s.id, user_id, decision, s.capture_epoch)
        metrics.consent.labels(decision.value).inc()
        log.info("meeting consent", extra={"session_id": s.id, "decision": decision.value})
        s = await self.reconcile(s, roster)
        return SessionView(s, roster, await self._decisions(s.id), user_id)

    async def live_view(self, user_id: str, channel_id: str) -> SessionView | None:
        await self._require_in_voice(user_id, channel_id)
        s = await self.store.live_by_channel(channel_id)
        if s is None:
            return None
        return SessionView(s, await self.roster(channel_id), await self._decisions(s.id), user_id)

    async def stop(self, user_id: str, session_id: str) -> SessionRow:
        s = await self.store.get(session_id)
        if s is None or s.status not in LIVE:
            raise SessionGone(session_id)
        # Someone who cannot read the channel learns nothing (404, not 403).
        if user_id != s.requested_by and not await self.can_read_channel(user_id, s.channel_id):
            raise SessionGone(session_id)
        if user_id != s.requested_by and not await self.is_manager(user_id, s.channel_id):
            raise AccessDenied(session_id)
        return await self.finish(s, "STOPPED")

    async def publish(self, user_id: str, session_id: str, *, traceparent: str | None) -> SessionRow:
        a = await self.access(user_id, session_id)
        s = a.session
        if not a.can_manage:
            raise AccessDenied(session_id)
        if s.status not in (Status.READY, Status.PARTIAL):
            raise NotReady(session_id)
        if s.visibility == "CHANNEL":
            return s
        event = OutboxEvent(
            "voice_memory.report.published",
            s.community_id,
            s.channel_id,
            {"session_id": s.id, "published_by": user_id, "status": s.status.value},
        )
        moved = await self.store.publish(s, user_id, events=[event], traceparent=traceparent)
        if moved is None:
            raise SessionConflict(session_id)
        log.info("meeting notes published", extra={"session_id": s.id})
        return moved

    async def delete(self, user_id: str, session_id: str) -> SessionRow:
        """Requester or channel manager: the session goes to DELETING and the
        worker purges transcript, memory and reports (consent receipts stay)."""
        s = await self.store.get(session_id)
        if s is None or s.status in (Status.DELETING, Status.DELETED):
            raise SessionGone(session_id)
        if not await self.can_read_channel(user_id, s.channel_id):
            raise SessionGone(session_id)
        if user_id != s.requested_by and not await self.is_manager(user_id, s.channel_id):
            raise AccessDenied(session_id)
        if s.status not in DONE:
            raise NotReady(session_id)  # stop it first; finalizing sessions finish in seconds
        for _ in range(MAX_CAS_RETRIES):
            moved = await self.store.move(s, Status.DELETING)
            if moved is not None:
                log.info("meeting deletion requested", extra={"session_id": s.id})
                return moved
            fresh = await self.store.get(s.id)
            if fresh is None or fresh.status not in DONE:
                raise SessionGone(session_id)
            s = fresh
        raise SessionConflict(session_id)

    # ---- read access --------------------------------------------------------
    async def access(self, user_id: str, session_id: str) -> Access:
        s = await self.store.get(session_id)
        if s is None or s.status in (Status.DELETING, Status.DELETED):
            raise SessionGone(session_id)
        if not await self.can_read_channel(user_id, s.channel_id):
            raise SessionGone(session_id)  # 404, never "exists but forbidden"
        manager = user_id == s.requested_by or await self.is_manager(user_id, s.channel_id)
        if s.visibility == "CHANNEL":
            return Access(s, user_id, None, True, manager)
        intervals = tuple((await self.store.presence(s.id, user_id)).get(user_id, []))
        if not intervals:
            raise SessionGone(session_id)
        # The meeting spans from the first presence to the last one (or now
        # while live): someone missing more than the slack sees no summary.
        everyone = await self._all_intervals(s.id)
        live_now = now_ms(s)
        first = min(i.from_ms for i in everyone)
        end = max(i.to_ms if i.to_ms is not None else live_now for i in everyone)
        full = covers(first, end, intervals, now_ms=live_now, slack_ms=SUMMARY_SLACK_MS)
        return Access(s, user_id, intervals, full, manager)

    async def _all_intervals(self, session_id: str) -> list[Interval]:
        out = [i for ivs in (await self.store.presence(session_id)).values() for i in ivs]
        return out or [Interval(0, 0)]

    async def history(
        self, user_id: str, channel_id: str, *, before: tuple[datetime, str] | None, limit: int
    ) -> list[dict[str, Any]]:
        """Meetings of a channel this user may open, newest first."""
        if not await self.can_read_channel(user_id, channel_id):
            raise AccessDenied(channel_id)
        rows = await self.store.history(channel_id, before=before, limit=limit)
        out: list[dict[str, Any]] = []
        for s in rows:
            if s.status == Status.DELETING:
                continue
            if s.visibility != "CHANNEL" and user_id not in (await self.store.presence(s.id, user_id)):
                continue
            out.append(session_json(s, me=user_id))
        return out

    # ---- state machine ------------------------------------------------------
    async def finish(self, s: SessionRow, reason: str, *, fence: int | None = None) -> SessionRow:
        """Capture ends: FINALIZING (the worker builds the report), or FAILED
        straight away when capture never started."""
        for _ in range(MAX_CAS_RETRIES):
            if s.status not in LIVE:
                return s
            target = Status.FAILED if s.status == Status.AWAITING_CONSENT else Status.FINALIZING
            moved = await self.store.move(s, target, end_reason=reason, fence=fence)
            if moved is not None:
                metrics.ended.labels(reason).inc()
                if target == Status.FAILED:
                    metrics.sessions_total.labels("never_started").inc()
                log.info("meeting capture ended", extra={"session_id": s.id, "reason": reason})
                return moved
            fresh = await self.store.get(s.id)
            if fresh is None:
                raise SessionGone(s.id)
            s = fresh
        return s

    async def reconcile(self, s: SessionRow, roster: Roster | None = None, *, fence: int | None = None) -> SessionRow:
        """Apply the consent rule and limits to the room as it is now (CAS, retried)."""
        for _ in range(MAX_CAS_RETRIES):
            if s.status not in LIVE:
                return s
            if not self.capture_enabled:
                return await self.finish(s, "KILL_SWITCH", fence=fence)
            age = datetime.now(UTC) - s.created_at
            if s.status == Status.AWAITING_CONSENT and age > AWAIT_CONSENT_TTL:
                return await self.finish(s, "EXPIRED", fence=fence)
            if age.total_seconds() > MAX_SESSION_S:
                return await self.finish(s, "MAX_DURATION", fence=fence)
            if roster is None:
                roster = await self.roster(s.channel_id)
            nxt = reconcile(s.status, roster.user_ids, await self._decisions(s.id))
            if nxt is None:
                return s
            if nxt.status == Status.FINALIZING:
                return await self.finish(s, nxt.end_reason or "STOPPED", fence=fence)
            moved = await self.store.move(s, nxt.status, new_epoch=nxt.new_epoch, fence=fence)
            if moved is not None:
                log.info(
                    "meeting session moved",
                    extra={"session_id": s.id, "from": s.status.value, "to": moved.status.value},
                )
                return moved
            fresh = await self.store.get(s.id)
            if fresh is None:
                raise SessionGone(s.id)
            s, roster = fresh, None
        return s

    async def housekeeping(self) -> None:
        """Sessions no worker holds still follow the room, the policy and the
        kill switch; finished sessions past retention go to DELETING."""
        for s in await self.store.unheld_live():
            try:
                if not await self.ai_allowed(s.community_id, s.channel_id):
                    await self.finish(s, "POLICY_DISABLED")
                    continue
                await self.reconcile(s)
            except Exception:
                log.warning("housekeeping failed", extra={"session_id": s.id}, exc_info=True)
        for s in await self.store.expired():
            moved = await self.store.move(s, Status.DELETING)
            if moved is not None:
                log.info("retention expired", extra={"session_id": s.id})


__all__ = [
    "POLICY_VERSION",
    "PURPOSE_MEDIA",
    "Access",
    "AccessDenied",
    "AiDisabledHere",
    "CaptureDisabled",
    "NotInVoice",
    "NotReady",
    "SessionGone",
    "SessionView",
    "Sessions",
    "now_ms",
    "session_json",
]
