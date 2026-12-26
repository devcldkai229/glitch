"""All-participant consent and lifecycle (AI-11 §4)."""

from __future__ import annotations

import pytest

from voice_memory.domain.session import (
    LIVE,
    TRANSITIONS,
    WORKED,
    Decision,
    Status,
    can_move,
    evaluate,
    reconcile,
)

G, D, W = Decision.GRANTED, Decision.DECLINED, Decision.WITHDRAWN


def test_everyone_must_grant() -> None:
    c = evaluate({"a", "b"}, {"a": G})
    assert not c.complete and c.missing == {"b"}
    assert evaluate({"a", "b"}, {"a": G, "b": G}).complete
    assert not evaluate(set(), {}).complete


def test_awaiting_starts_only_when_complete() -> None:
    assert reconcile(Status.AWAITING_CONSENT, {"a", "b"}, {"a": G}) is None
    n = reconcile(Status.AWAITING_CONSENT, {"a", "b"}, {"a": G, "b": G})
    assert n is not None and n.status == Status.STARTING


def test_newcomer_pauses_with_new_epoch() -> None:
    n = reconcile(Status.ACTIVE, {"a", "b", "c"}, {"a": G, "b": G})
    assert n is not None and n.status == Status.PAUSED_CONSENT and n.new_epoch
    n = reconcile(Status.PAUSED_CONSENT, {"a", "b", "c"}, {"a": G, "b": G, "c": G})
    assert n is not None and n.status == Status.STARTING


@pytest.mark.parametrize(("decision", "reason"), [(D, "CONSENT_DECLINED"), (W, "CONSENT_WITHDRAWN")])
def test_refusal_finalizes(decision: Decision, reason: str) -> None:
    n = reconcile(Status.ACTIVE, {"a", "b"}, {"a": G, "b": decision})
    assert n is not None and n.status == Status.FINALIZING and n.end_reason == reason


def test_empty_room_finalizes_and_leaving_refuser_does_not_block() -> None:
    n = reconcile(Status.ACTIVE, set(), {"a": G})
    assert n is not None and n.status == Status.FINALIZING and n.end_reason == "ROOM_EMPTY"
    # Someone who declined and left is no longer in the room: the rest continue.
    assert reconcile(Status.ACTIVE, {"a"}, {"a": G, "b": D}) is None


def test_lifecycle_edges() -> None:
    assert can_move(Status.ACTIVE, Status.FINALIZING)
    assert not can_move(Status.READY, Status.ACTIVE)
    assert not can_move(Status.DELETED, Status.READY)
    assert TRANSITIONS[Status.DELETED] == frozenset()
    assert Status.AWAITING_CONSENT not in WORKED and Status.FINALIZING in WORKED
    assert reconcile(Status.READY, {"a"}, {}) is None
    assert all(s in TRANSITIONS for s in LIVE)
