"""Meeting session lifecycle and the all-participant consent rule (AI-11 §4).

V1 policy (GL-ADR-064):
- Durable meeting notes need a GRANTED decision for purpose MEETING_NOTES
  from every human admitted to the room. AI-10 caption consent never counts.
- Anyone declining or withdrawing stops capture and the session goes to
  FINALIZING with what was captured before (the notes stay theirs to delete).
- A participant joining without a decision pauses capture (new epoch); the
  paused interval is a CONSENT_PENDING gap, never processed.
- Stop, an empty room, the 8-hour cap or a policy change also finalize.
"""

from __future__ import annotations

from collections.abc import Iterable, Mapping
from dataclasses import dataclass
from enum import StrEnum

# v1 (2026-12-03): speech is transcribed and analysed by the Meta Model API
# (Standard mode, not used for training); transcript kept 30 days.
POLICY_VERSION = 1
PURPOSE = "MEETING_NOTES"
RETENTION_DAYS = 30
MAX_SESSION_S = 8 * 3600


class Status(StrEnum):
    AWAITING_CONSENT = "AWAITING_CONSENT"
    STARTING = "STARTING"
    ACTIVE = "ACTIVE"
    PAUSED_CONSENT = "PAUSED_CONSENT"
    DEGRADED = "DEGRADED"
    FINALIZING = "FINALIZING"
    READY = "READY"
    PARTIAL = "PARTIAL"
    FAILED = "FAILED"
    DELETING = "DELETING"
    DELETED = "DELETED"


class Decision(StrEnum):
    GRANTED = "GRANTED"
    DECLINED = "DECLINED"
    WITHDRAWN = "WITHDRAWN"


# Capture side: the room is (or may become) captured.
LIVE = frozenset({Status.AWAITING_CONSENT, Status.STARTING, Status.ACTIVE, Status.PAUSED_CONSENT, Status.DEGRADED})
CAPTURING = frozenset({Status.ACTIVE, Status.DEGRADED})
# Has artifacts a reader can open.
DONE = frozenset({Status.READY, Status.PARTIAL, Status.FAILED})
# The worker holds a lease for these.
WORKED = LIVE - {Status.AWAITING_CONSENT} | {Status.FINALIZING, Status.DELETING}

TRANSITIONS: dict[Status, frozenset[Status]] = {
    Status.AWAITING_CONSENT: frozenset({Status.STARTING, Status.FINALIZING, Status.FAILED}),
    Status.STARTING: frozenset({Status.ACTIVE, Status.PAUSED_CONSENT, Status.FINALIZING, Status.FAILED}),
    Status.ACTIVE: frozenset({Status.PAUSED_CONSENT, Status.DEGRADED, Status.FINALIZING}),
    Status.PAUSED_CONSENT: frozenset({Status.STARTING, Status.ACTIVE, Status.FINALIZING}),
    Status.DEGRADED: frozenset({Status.ACTIVE, Status.PAUSED_CONSENT, Status.FINALIZING}),
    Status.FINALIZING: frozenset({Status.READY, Status.PARTIAL, Status.FAILED}),
    Status.READY: frozenset({Status.DELETING, Status.READY}),
    Status.PARTIAL: frozenset({Status.DELETING, Status.PARTIAL}),
    Status.FAILED: frozenset({Status.DELETING}),
    Status.DELETING: frozenset({Status.DELETED}),
    Status.DELETED: frozenset(),
}


def can_move(src: Status, dst: Status) -> bool:
    return dst in TRANSITIONS[src]


@dataclass(frozen=True)
class ConsentState:
    missing: frozenset[str]
    refused: frozenset[str]
    granted: frozenset[str]

    @property
    def complete(self) -> bool:
        return not self.missing and not self.refused and bool(self.granted)


def evaluate(roster: Iterable[str], decisions: Mapping[str, Decision]) -> ConsentState:
    present = set(roster)
    granted = {u for u in present if decisions.get(u) == Decision.GRANTED}
    refused = {u for u in present if decisions.get(u) in (Decision.DECLINED, Decision.WITHDRAWN)}
    return ConsentState(frozenset(present - granted - refused), frozenset(refused), frozenset(granted))


@dataclass(frozen=True)
class Next:
    status: Status
    new_epoch: bool = False
    end_reason: str | None = None


def reconcile(status: Status, roster: Iterable[str], decisions: Mapping[str, Decision]) -> Next | None:
    """Where a live session goes for the room as it is now; None = stay."""
    if status not in LIVE:
        return None
    present = list(roster)
    if not present:
        return Next(Status.FINALIZING, end_reason="ROOM_EMPTY")
    c = evaluate(present, decisions)
    if c.refused:
        withdrawn = any(decisions.get(u) == Decision.WITHDRAWN for u in c.refused)
        return Next(Status.FINALIZING, end_reason="CONSENT_WITHDRAWN" if withdrawn else "CONSENT_DECLINED")
    if status in CAPTURING or status == Status.STARTING:
        return Next(Status.PAUSED_CONSENT, new_epoch=True) if c.missing else None
    if c.complete and status in (Status.AWAITING_CONSENT, Status.PAUSED_CONSENT):
        return Next(Status.STARTING)
    return None
