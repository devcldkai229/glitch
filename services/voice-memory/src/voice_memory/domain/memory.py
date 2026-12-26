"""Structured meeting memory: evidence-checked candidates and a deterministic
reducer (AI-11 §5.4, §5.5).

The model proposes; this module decides. A candidate without evidence that
exists in the window is dropped ("no evidence, no fact"). The reducer keeps
one item per (kind, key), only moves states along the lifecycle below, never
lets the model confirm anything, and keeps history: a later decision that
replaces an earlier one marks the earlier one SUPERSEDED instead of
rewriting it. Silence is not consensus: AGREED_IN_TRANSCRIPT needs a cited
statement of agreement, which the prompt asks for and the evidence check
enforces by requiring at least one cited segment.
"""

from __future__ import annotations

import re
import unicodedata
from collections.abc import Callable, Iterable, Mapping
from dataclasses import dataclass, field, replace
from enum import StrEnum


class Kind(StrEnum):
    DECISION = "DECISION"
    ACTION = "ACTION"
    TOPIC = "TOPIC"
    QUESTION = "QUESTION"


# States the model may propose, per kind.
MODEL_STATES: dict[Kind, frozenset[str]] = {
    Kind.DECISION: frozenset({"PROPOSED", "CONTESTED", "AGREED_IN_TRANSCRIPT", "NEEDS_CONFIRMATION", "REVOKED"}),
    Kind.ACTION: frozenset({"CANDIDATE", "SUPERSEDED"}),
    Kind.TOPIC: frozenset({"NOTED"}),
    Kind.QUESTION: frozenset({"OPEN", "ANSWERED"}),
}
INITIAL: dict[Kind, str] = {
    Kind.DECISION: "PROPOSED",
    Kind.ACTION: "CANDIDATE",
    Kind.TOPIC: "NOTED",
    Kind.QUESTION: "OPEN",
}

# Lifecycle moves the transcript (the model) may cause.
_MODEL_MOVES: dict[str, frozenset[str]] = {
    "PROPOSED": frozenset({"CONTESTED", "AGREED_IN_TRANSCRIPT", "NEEDS_CONFIRMATION", "REVOKED", "SUPERSEDED"}),
    "CONTESTED": frozenset({"PROPOSED", "AGREED_IN_TRANSCRIPT", "NEEDS_CONFIRMATION", "REVOKED", "SUPERSEDED"}),
    "AGREED_IN_TRANSCRIPT": frozenset({"CONTESTED", "NEEDS_CONFIRMATION", "REVOKED", "SUPERSEDED"}),
    "NEEDS_CONFIRMATION": frozenset({"AGREED_IN_TRANSCRIPT", "CONTESTED", "REVOKED", "SUPERSEDED"}),
    "CANDIDATE": frozenset({"SUPERSEDED"}),
    "OPEN": frozenset({"ANSWERED"}),
    "NOTED": frozenset(),
    # Terminal for the model: only a person changes these.
    "SUPERSEDED": frozenset(),
    "REVOKED": frozenset(),
    "CONFIRMED_BY_USER": frozenset(),
    "CONFIRMED": frozenset(),
    "REJECTED": frozenset(),
    "ANSWERED": frozenset(),
}

# What a person may do (confirm / reject), from which states.
USER_MOVES: dict[Kind, dict[str, frozenset[str]]] = {
    Kind.DECISION: {
        "CONFIRMED_BY_USER": frozenset({"PROPOSED", "CONTESTED", "AGREED_IN_TRANSCRIPT", "NEEDS_CONFIRMATION"}),
        "REVOKED": frozenset({"PROPOSED", "CONTESTED", "AGREED_IN_TRANSCRIPT", "NEEDS_CONFIRMATION"}),
    },
    Kind.ACTION: {
        "CONFIRMED": frozenset({"CANDIDATE"}),
        "REJECTED": frozenset({"CANDIDATE", "CONFIRMED"}),
    },
}

MAX_EVIDENCE = 24
MAX_STATEMENT = 400

_SLUG = re.compile(r"[^a-z0-9]+")


def fold(text: str) -> str:
    """Lower-case, accents removed (đ -> d): matching with or without diacritics."""
    t = unicodedata.normalize("NFD", text.lower().replace("đ", "d"))
    return "".join(ch for ch in t if unicodedata.category(ch) != "Mn")


def key_of(raw: str) -> str:
    """Stable item key from the model's short label (accent-folded slug)."""
    return _SLUG.sub("-", fold(raw)).strip("-")[:60] or "item"


@dataclass(frozen=True)
class Candidate:
    kind: Kind
    key: str
    statement: str
    state: str
    evidence: tuple[str, ...]
    assignee: str | None = None  # a participant label (S1, S2…) from the prompt
    due_phrase: str | None = None
    supersedes: str | None = None  # key of an earlier DECISION this one replaces


@dataclass(frozen=True)
class SegmentRef:
    segment_id: str
    participant_id: str
    start_ms: int
    end_ms: int


@dataclass(frozen=True)
class Item:
    id: str
    kind: Kind
    key: str
    state: str
    statement: str
    evidence: tuple[str, ...]
    first_ms: int
    last_ms: int
    assignee_id: str | None = None
    due_phrase: str | None = None
    supersedes_id: str | None = None
    version: int = 1
    confirmed: bool = False
    confirmed_by: str | None = None
    done: bool = False


@dataclass
class Rejection:
    reasons: list[str] = field(default_factory=list)

    def add(self, why: str) -> None:
        self.reasons.append(why)


def parse_candidates(raw: object, rejected: Rejection) -> list[Candidate]:
    """Model JSON -> candidates; malformed entries are dropped with a reason."""
    out: list[Candidate] = []
    items = raw.get("items") if isinstance(raw, dict) else None
    if not isinstance(items, list):
        rejected.add("no_items_array")
        return out
    for it in items[:60]:
        if not isinstance(it, dict):
            rejected.add("not_object")
            continue
        try:
            kind = Kind(str(it.get("kind", "")).upper())
        except ValueError:
            rejected.add("bad_kind")
            continue
        state = str(it.get("state") or INITIAL[kind]).upper()
        if state not in MODEL_STATES[kind]:
            rejected.add("bad_state")
            continue
        statement = " ".join(str(it.get("statement") or "").split())[:MAX_STATEMENT]
        evidence = tuple(str(e) for e in (it.get("evidence") or []) if isinstance(e, str | int))
        if not statement:
            rejected.add("empty_statement")
            continue
        out.append(
            Candidate(
                kind=kind,
                key=key_of(str(it.get("key") or statement)),
                statement=statement,
                state=state,
                evidence=evidence,
                assignee=(str(it["assignee"]).strip() or None) if it.get("assignee") else None,
                due_phrase=(" ".join(str(it["due"]).split())[:80] or None) if it.get("due") else None,
                supersedes=key_of(str(it["supersedes"])) if it.get("supersedes") else None,
            )
        )
    return out


def resolve_evidence(
    c: Candidate, refs: Mapping[str, SegmentRef], rejected: Rejection
) -> tuple[Candidate, list[SegmentRef]] | None:
    """Keep only cited segments that exist in this window; none left -> drop.
    Labels like "T3" (prompt line numbers) are mapped by the caller."""
    found = [refs[e] for e in dict.fromkeys(c.evidence) if e in refs]
    if not found:
        rejected.add("no_valid_evidence")
        return None
    return replace(c, evidence=tuple(r.segment_id for r in found)), found


def _merge_evidence(old: tuple[str, ...], new: Iterable[str]) -> tuple[str, ...]:
    merged = list(dict.fromkeys([*old, *new]))
    return tuple(merged[-MAX_EVIDENCE:])


@dataclass(frozen=True)
class Change:
    item: Item
    created: bool
    from_state: str | None


def reduce(
    existing: Mapping[tuple[Kind, str], Item],
    candidates: Iterable[tuple[Candidate, list[SegmentRef]]],
    *,
    new_id: Callable[[], str],
    assignees: Mapping[str, str],
) -> list[Change]:
    """Apply one window's validated candidates to the current items."""
    items = dict(existing)
    changes: dict[tuple[Kind, str], Change] = {}

    def put(item: Item, created: bool, from_state: str | None) -> None:
        items[(item.kind, item.key)] = item
        prev = changes.get((item.kind, item.key))
        changes[(item.kind, item.key)] = Change(
            item, created or (prev.created if prev else False), prev.from_state if prev else from_state
        )

    for c, refs in candidates:
        first = min(r.start_ms for r in refs)
        last = max(r.end_ms for r in refs)
        assignee = assignees.get(c.assignee) if c.assignee and c.kind == Kind.ACTION else None
        cur = items.get((c.kind, c.key))
        supersedes_id: str | None = None
        if c.kind == Kind.DECISION and c.supersedes and c.supersedes != c.key:
            old = items.get((Kind.DECISION, c.supersedes))
            if old is not None and "SUPERSEDED" in _MODEL_MOVES.get(old.state, frozenset()):
                put(replace(old, state="SUPERSEDED", version=old.version + 1), False, old.state)
                supersedes_id = old.id
        if cur is None:
            put(
                Item(
                    id=new_id(),
                    kind=c.kind,
                    key=c.key,
                    state=c.state,
                    statement=c.statement,
                    evidence=c.evidence,
                    first_ms=first,
                    last_ms=last,
                    assignee_id=assignee,
                    due_phrase=c.due_phrase if c.kind == Kind.ACTION else None,
                    supersedes_id=supersedes_id,
                ),
                True,
                None,
            )
            continue
        state = cur.state
        if c.state != cur.state and c.state in _MODEL_MOVES.get(cur.state, frozenset()):
            state = c.state
        moved = state != cur.state
        put(
            replace(
                cur,
                state=state,
                # A decision keeps the wording that was agreed unless its state
                # moves; a different choice is a new item that supersedes it.
                statement=c.statement
                if moved or (c.kind != Kind.DECISION and len(c.statement) > len(cur.statement))
                else cur.statement,
                evidence=_merge_evidence(cur.evidence, c.evidence),
                last_ms=max(cur.last_ms, last),
                first_ms=min(cur.first_ms, first),
                assignee_id=cur.assignee_id or assignee,
                due_phrase=cur.due_phrase or (c.due_phrase if c.kind == Kind.ACTION else None),
                supersedes_id=cur.supersedes_id or supersedes_id,
                version=cur.version + 1,
            ),
            False,
            cur.state,
        )
    return list(changes.values())


def user_move(item: Item, to: str) -> bool:
    return item.state in USER_MOVES.get(item.kind, {}).get(to, frozenset())


_POSITIVE = frozenset({"CONFIRMED", "CONFIRMED_BY_USER"})


def may_decide(
    item: Item, to: str, *, user_id: str, can_manage: bool, participant: bool, assignee_id: str | None
) -> bool:
    """Who may confirm, reject or reassign an item (security review 2026-12-06).

    Reading the notes is not enough. A channel manager may do anything. A
    meeting participant may confirm (and take an unassigned action item for
    themselves); rejecting or revoking is for managers, except that whoever
    confirmed an item may take their own confirmation back. Reassigning an
    item to someone else is for managers only."""
    if can_manage:
        return True
    if not participant:
        return False
    reassign = assignee_id is not None and assignee_id != item.assignee_id
    if reassign and not (assignee_id == user_id and item.assignee_id is None):
        return False
    if to in _POSITIVE:
        return True
    return item.state in _POSITIVE and item.confirmed_by == user_id


def can_track(item: Item, user_id: str) -> bool:
    """A confirmed action item is ticked done (or reopened) by its assignee or
    by whoever confirmed it."""
    return item.kind == Kind.ACTION and item.state == "CONFIRMED" and user_id in {item.assignee_id, item.confirmed_by}


# ---- access by presence (history policy PRESENT_ONLY) -----------------------


@dataclass(frozen=True)
class Interval:
    from_ms: int
    to_ms: int | None  # None = still present


def visible(start_ms: int, end_ms: int, intervals: Iterable[Interval], *, now_ms: int) -> bool:
    """A span is visible to someone present for most of it (slack for the
    VAD pre-roll and clock skew at a join or leave)."""
    slack = 2000
    for iv in intervals:
        end = iv.to_ms if iv.to_ms is not None else now_ms
        if start_ms >= iv.from_ms - slack and end_ms <= end + slack:
            return True
    return False


def covers(span_from: int, span_to: int, intervals: Iterable[Interval], *, now_ms: int, slack_ms: int = 60_000) -> bool:
    """Whether the intervals cover [span_from, span_to] up to `slack_ms` of
    total absence: who was there for (almost) the whole meeting may read the
    meeting-wide summary."""
    ivs = sorted(intervals, key=lambda i: i.from_ms)
    missing = 0
    cursor = span_from
    for iv in ivs:
        end = iv.to_ms if iv.to_ms is not None else now_ms
        if iv.from_ms > cursor:
            missing += min(iv.from_ms, span_to) - cursor
        cursor = max(cursor, end)
        if cursor >= span_to:
            break
    if cursor < span_to:
        missing += span_to - cursor
    return missing <= slack_ms
