"""Speech session lifecycle and the all-participant consent rule (AI-10 §4).

V1 policy (owner-approved defaults, see GL-ADR-062):
- Server-side capture of a voice room needs a GRANTED decision from every
  human participant currently admitted to the room.
- Anyone declining or withdrawing ends the session (no silent resumption);
  the requester may ask again.
- A participant who joins without a decision pauses capture (PAUSED_CONSENT,
  new capture epoch) until they grant; audio of that interval is never
  processed.
- Captions are transient: nothing about what was said is stored.
"""

from __future__ import annotations

from collections.abc import Iterable, Mapping
from dataclasses import dataclass
from enum import StrEnum

POLICY_VERSION = 2  # v2 (2026-12-03): speech and text are processed by the Meta Model API (GL-ADR-063)
PURPOSES = "LIVE_CAPTION,LIVE_TRANSLATION"


class Status(StrEnum):
    AWAITING_CONSENT = "AWAITING_CONSENT"
    STARTING = "STARTING"
    ACTIVE = "ACTIVE"
    PAUSED_CONSENT = "PAUSED_CONSENT"
    DEGRADED = "DEGRADED"
    STOPPING = "STOPPING"
    ENDED = "ENDED"
    FAILED = "FAILED"


class Decision(StrEnum):
    GRANTED = "GRANTED"
    DECLINED = "DECLINED"
    WITHDRAWN = "WITHDRAWN"


LIVE = frozenset(
    {Status.AWAITING_CONSENT, Status.STARTING, Status.ACTIVE, Status.PAUSED_CONSENT, Status.DEGRADED, Status.STOPPING}
)
CAPTURING = frozenset({Status.ACTIVE, Status.DEGRADED})

TRANSITIONS: dict[Status, frozenset[Status]] = {
    Status.AWAITING_CONSENT: frozenset({Status.STARTING, Status.ENDED}),
    Status.STARTING: frozenset({Status.ACTIVE, Status.PAUSED_CONSENT, Status.FAILED, Status.ENDED, Status.STOPPING}),
    Status.ACTIVE: frozenset({Status.PAUSED_CONSENT, Status.DEGRADED, Status.STOPPING, Status.ENDED}),
    Status.PAUSED_CONSENT: frozenset({Status.STARTING, Status.ACTIVE, Status.STOPPING, Status.ENDED}),
    Status.DEGRADED: frozenset({Status.ACTIVE, Status.PAUSED_CONSENT, Status.STOPPING, Status.ENDED}),
    Status.STOPPING: frozenset({Status.ENDED}),
    Status.ENDED: frozenset(),
    Status.FAILED: frozenset(),
}


def can_move(src: Status, dst: Status) -> bool:
    return dst in TRANSITIONS[src]


@dataclass(frozen=True)
class ConsentState:
    """Consent of the current roster."""

    missing: frozenset[str]  # in the room, no decision yet
    refused: frozenset[str]  # in the room, DECLINED or WITHDRAWN
    granted: frozenset[str]

    @property
    def complete(self) -> bool:
        return not self.missing and not self.refused and bool(self.granted)


def evaluate(roster: Iterable[str], decisions: Mapping[str, Decision]) -> ConsentState:
    present = set(roster)
    granted = {u for u in present if decisions.get(u) == Decision.GRANTED}
    refused = {u for u in present if decisions.get(u) in (Decision.DECLINED, Decision.WITHDRAWN)}
    return ConsentState(
        missing=frozenset(present - granted - refused), refused=frozenset(refused), granted=frozenset(granted)
    )


@dataclass(frozen=True)
class Next:
    status: Status
    new_epoch: bool = False
    end_reason: str | None = None


def reconcile(status: Status, roster: Iterable[str], decisions: Mapping[str, Decision]) -> Next | None:
    """Where a live session goes given who is in the room now; None = stay."""
    if status not in LIVE or status == Status.STOPPING:
        return None
    present = list(roster)
    if not present:
        return Next(Status.ENDED, end_reason="ROOM_EMPTY")
    c = evaluate(present, decisions)
    if c.refused:
        reason = (
            "CONSENT_WITHDRAWN"
            if any(decisions.get(u) == Decision.WITHDRAWN for u in c.refused)
            else "CONSENT_DECLINED"
        )
        return Next(Status.ENDED, end_reason=reason)
    if status in CAPTURING or status == Status.STARTING:
        if c.missing:
            return Next(Status.PAUSED_CONSENT, new_epoch=True)
        return None
    if c.complete and status in (Status.AWAITING_CONSENT, Status.PAUSED_CONSENT):
        return Next(Status.STARTING)
    return None
