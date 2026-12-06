"""Reducer, evidence check and presence access (AI-11 §5.4-§5.5, §9)."""

from __future__ import annotations

import itertools

from voice_memory.domain.memory import (
    Interval,
    Item,
    Kind,
    Rejection,
    SegmentRef,
    covers,
    key_of,
    parse_candidates,
    reduce,
    resolve_evidence,
    user_move,
    visible,
)

REFS = {
    "T1": SegmentRef("seg-1", "u1", 1_000, 4_000),
    "T2": SegmentRef("seg-2", "u2", 5_000, 9_000),
    "T3": SegmentRef("seg-3", "u1", 10_000, 12_000),
}
ASSIGNEES = {"S1": "u1", "S2": "u2"}


def _ids() -> itertools.count[int]:
    return itertools.count(1)


def _run(existing: dict[tuple[Kind, str], Item], raw: object) -> tuple[list, Rejection]:  # type: ignore[type-arg]
    rej = Rejection()
    valid = []
    for c in parse_candidates(raw, rej):
        r = resolve_evidence(c, REFS, rej)
        if r is not None:
            valid.append(r)
    counter = _ids()
    return reduce(existing, valid, new_id=lambda: f"item-{next(counter)}", assignees=ASSIGNEES), rej


def _item(changes: list, kind: Kind, key: str) -> Item:  # type: ignore[type-arg]
    return next(c.item for c in changes if c.item.kind == kind and c.item.key == key)


def test_key_is_accent_folded_slug() -> None:
    assert key_of("Chọn Database") == "chon-database"
    assert key_of("Đổi ngày deploy!") == "doi-ngay-deploy"
    assert key_of("   ") == "item"


def test_no_evidence_no_fact() -> None:
    raw = {
        "items": [
            {"kind": "DECISION", "key": "db", "statement": "Use MongoDB", "state": "PROPOSED", "evidence": ["T9"]},
            {"kind": "TOPIC", "key": "x", "statement": "Budget", "state": "NOTED", "evidence": []},
        ]
    }
    changes, rej = _run({}, raw)
    assert changes == []
    assert rej.reasons.count("no_valid_evidence") == 2


def test_malformed_candidates_are_dropped_with_reasons() -> None:
    raw = {
        "items": [
            {"kind": "VOTE", "statement": "x", "evidence": ["T1"]},
            {"kind": "DECISION", "statement": "x", "state": "CONFIRMED_BY_USER", "evidence": ["T1"]},
            {"kind": "ACTION", "statement": "", "evidence": ["T1"]},
            "oops",
        ]
    }
    changes, rej = _run({}, raw)
    assert changes == []
    assert sorted(rej.reasons) == ["bad_kind", "bad_state", "empty_statement", "not_object"]
    rej2 = Rejection()
    assert parse_candidates({"notes": "x"}, rej2) == [] and rej2.reasons == ["no_items_array"]


def test_model_can_never_confirm() -> None:
    raw = {"items": [{"kind": "ACTION", "key": "a", "statement": "x", "state": "CONFIRMED", "evidence": ["T1"]}]}
    changes, rej = _run({}, raw)
    assert changes == [] and rej.reasons == ["bad_state"]


def test_mongodb_then_postgresql_supersedes() -> None:
    first, _ = _run(
        {},
        {
            "items": [
                {
                    "kind": "DECISION",
                    "key": "database mongodb",
                    "statement": "Dùng MongoDB cho dự án",
                    "state": "AGREED_IN_TRANSCRIPT",
                    "evidence": ["T1", "T2"],
                }
            ]
        },
    )
    mongo = _item(first, Kind.DECISION, "database-mongodb")
    assert mongo.state == "AGREED_IN_TRANSCRIPT" and mongo.evidence == ("seg-1", "seg-2")
    second, _ = _run(
        {(mongo.kind, mongo.key): mongo},
        {
            "items": [
                {
                    "kind": "DECISION",
                    "key": "database postgresql",
                    "statement": "Chuyển sang PostgreSQL thay cho MongoDB",
                    "state": "AGREED_IN_TRANSCRIPT",
                    "evidence": ["T3"],
                    "supersedes": "database mongodb",
                }
            ]
        },
    )
    old = _item(second, Kind.DECISION, "database-mongodb")
    new = _item(second, Kind.DECISION, "database-postgresql")
    assert old.state == "SUPERSEDED" and old.version == mongo.version + 1
    assert old.statement == mongo.statement  # history kept, not rewritten
    assert new.supersedes_id == mongo.id and new.state == "AGREED_IN_TRANSCRIPT"


def test_null_assignee_and_due_stay_null() -> None:
    changes, _ = _run(
        {},
        {
            "items": [
                {
                    "kind": "ACTION",
                    "key": "write doc",
                    "statement": "Ai đó viết tài liệu",
                    "state": "CANDIDATE",
                    "evidence": ["T1"],
                    "assignee": "",
                    "due": "",
                },
                {
                    "kind": "ACTION",
                    "key": "deploy",
                    "statement": "Lan deploy",
                    "state": "CANDIDATE",
                    "evidence": ["T2"],
                    "assignee": "S2",
                    "due": "thứ sáu tuần sau",
                },
                {
                    "kind": "ACTION",
                    "key": "ghost",
                    "statement": "Unknown person",
                    "state": "CANDIDATE",
                    "evidence": ["T3"],
                    "assignee": "S9",
                },
            ]
        },
    )
    doc = _item(changes, Kind.ACTION, "write-doc")
    deploy = _item(changes, Kind.ACTION, "deploy")
    ghost = _item(changes, Kind.ACTION, "ghost")
    assert doc.assignee_id is None and doc.due_phrase is None
    assert deploy.assignee_id == "u2" and deploy.due_phrase == "thứ sáu tuần sau"
    assert ghost.assignee_id is None  # an unknown label never becomes a person


def test_terminal_states_do_not_move_and_evidence_merges() -> None:
    confirmed = Item("i1", Kind.DECISION, "db", "CONFIRMED_BY_USER", "Use PG", ("seg-1",), 1_000, 4_000, version=3)
    changes, _ = _run(
        {(Kind.DECISION, "db"): confirmed},
        {"items": [{"kind": "DECISION", "key": "db", "statement": "Use PG", "state": "CONTESTED", "evidence": ["T3"]}]},
    )
    it = _item(changes, Kind.DECISION, "db")
    assert it.state == "CONFIRMED_BY_USER"
    assert it.evidence == ("seg-1", "seg-3") and it.last_ms == 12_000 and it.version == 4


def test_user_moves() -> None:
    action = Item("i", Kind.ACTION, "a", "CANDIDATE", "x", ("s",), 0, 1)
    assert user_move(action, "CONFIRMED") and user_move(action, "REJECTED")
    assert not user_move(action, "CONFIRMED_BY_USER")
    topic = Item("t", Kind.TOPIC, "t", "NOTED", "x", ("s",), 0, 1)
    assert not user_move(topic, "CONFIRMED")


def test_presence_visibility_and_coverage() -> None:
    late = [Interval(600_000, None)]
    assert not visible(10_000, 14_000, late, now_ms=900_000)
    assert visible(700_000, 705_000, late, now_ms=900_000)
    assert visible(598_500, 603_000, late, now_ms=900_000)  # VAD pre-roll slack
    left_and_back = [Interval(0, 300_000), Interval(330_000, 900_000)]
    assert covers(0, 900_000, left_and_back, now_ms=900_000)  # 30 s away < 60 s slack
    assert not covers(0, 900_000, late, now_ms=900_000)
    assert covers(0, 900_000, [Interval(30_000, None)], now_ms=900_000)


def test_decision_keeps_agreed_wording_when_state_does_not_move() -> None:
    agreed = Item("i1", Kind.DECISION, "db", "AGREED_IN_TRANSCRIPT", "Use MongoDB", ("seg-1",), 1_000, 4_000)
    changes, _ = _run(
        {(Kind.DECISION, "db"): agreed},
        {
            "items": [
                {
                    "kind": "DECISION",
                    "key": "db",
                    "statement": "Use PostgreSQL instead of MongoDB for everything",
                    "state": "AGREED_IN_TRANSCRIPT",
                    "evidence": ["T3"],
                }
            ]
        },
    )
    assert _item(changes, Kind.DECISION, "db").statement == "Use MongoDB"


def _action(**kw: object) -> Item:
    base: dict[str, object] = {
        "id": "i1",
        "kind": Kind.ACTION,
        "key": "ci",
        "state": "CONFIRMED",
        "statement": "S1 sets up CI",
        "evidence": ("s1",),
        "first_ms": 0,
        "last_ms": 1,
        "assignee_id": "u-assignee",
        "confirmed_by": "u-confirmer",
    }
    base.update(kw)
    return Item(**base)  # type: ignore[arg-type]


def test_only_assignee_or_confirmer_tracks_a_confirmed_action() -> None:
    from voice_memory.domain.memory import can_track

    assert can_track(_action(), "u-assignee")
    assert can_track(_action(), "u-confirmer")
    assert not can_track(_action(), "u-other")
    assert not can_track(_action(state="CANDIDATE"), "u-assignee")
    assert not can_track(_action(kind=Kind.DECISION, state="CONFIRMED_BY_USER"), "u-confirmer")
    assert not can_track(_action(assignee_id=None, confirmed_by=None), "u-other")


def test_action_cursor_round_trips_and_rejects_garbage() -> None:
    from datetime import UTC, datetime

    import pytest

    from voice_memory.application.notes import BadCursor, _cursor, _parse_cursor

    at = datetime(2026, 12, 3, 9, 30, tzinfo=UTC)
    assert _parse_cursor(_cursor(at, "item-1")) == (at, "item-1")
    with pytest.raises(BadCursor):
        _parse_cursor("not-a-cursor")


def test_reading_is_not_deciding() -> None:
    from voice_memory.domain.memory import may_decide

    cand = _action(state="CANDIDATE", assignee_id=None, confirmed_by=None)
    confirmed = _action()  # CONFIRMED by u-confirmer, assigned to u-assignee

    def decide(
        item: Item, to: str, user: str, *, manage: bool = False, part: bool = True, assignee: str | None = None
    ) -> bool:
        return may_decide(item, to, user_id=user, can_manage=manage, participant=part, assignee_id=assignee)

    # A reader who was not in the meeting decides nothing; a manager decides anything.
    assert not decide(cand, "CONFIRMED", "u-reader", part=False)
    assert decide(cand, "REJECTED", "u-mgr", manage=True, part=False)
    assert decide(confirmed, "REJECTED", "u-mgr", manage=True, part=False)
    # A participant confirms, and may take an unassigned item for themselves...
    assert decide(cand, "CONFIRMED", "u-p")
    assert decide(cand, "CONFIRMED", "u-p", assignee="u-p")
    # ...but not assign it to someone else, nor reassign an assigned one.
    assert not decide(cand, "CONFIRMED", "u-p", assignee="u-q")
    assert not decide(_action(state="CANDIDATE", confirmed_by=None), "CONFIRMED", "u-p", assignee="u-p")
    # Rejecting is for managers, except taking back one's own confirmation.
    assert not decide(cand, "REJECTED", "u-p")
    assert not decide(confirmed, "REJECTED", "u-p")
    assert decide(confirmed, "REJECTED", "u-confirmer")
