"""Reading and confirming meeting notes (AI-11 §8, §10).

Every view is cut to what the reader may see (Access): transcript lines and
items inside their presence intervals, the meeting-wide summary only when
they cover the meeting or it was published. Confirmations are a person's
decision, compare-and-set on the item version, recorded with who and when;
a confirmed action item with an assignee emits (ids only, never meeting text)
`voice_memory.action_item.confirmed` through the outbox.
"""

from __future__ import annotations

import base64
import json
import re
from datetime import datetime
from typing import Any, Protocol

from glitch_ai.speech.languages import guess
from voice_memory.adapters.postgres.store import OutboxEvent, SessionConflict, Store, item_from_row
from voice_memory.application.analysis import Speakers
from voice_memory.application.ask import Asker
from voice_memory.application.sessions import Access, AccessDenied, NotReady, SessionGone, session_json
from voice_memory.domain.memory import Item, Kind, can_track, may_decide, user_move
from voice_memory.domain.session import DONE, LIVE


class ItemNotFound(Exception):
    """ITEM_NOT_FOUND."""


class InvalidMove(Exception):
    """INVALID_TRANSITION: the item is not in a state this move applies to."""


class NotAParticipant(Exception):
    """ASSIGNEE_INVALID: an action item can only be assigned to a participant."""


_CITE = re.compile(r"\s*\[E\d{1,3}\]")
_CLOSED = frozenset({"SUPERSEDED", "REVOKED", "REJECTED"})
_LABELS = {
    "vi": {"decision": "Quyết định", "action": "Việc cần làm", "untitled": "Cuộc họp"},
    "en": {"decision": "Decision", "action": "Action item", "untitled": "Meeting"},
}


class DecisionForbidden(Exception):
    """DECISION_FORBIDDEN: reading the notes does not allow deciding on them (may_decide)."""


class NotTrackable(Exception):
    """NOT_TRACKABLE: only the assignee or the confirmer ticks a confirmed action item."""


class BadCursor(Exception):
    """INVALID_CURSOR."""


class AccessCheck(Protocol):
    async def __call__(self, user_id: str, session_id: str) -> Access: ...


def _cursor(at: datetime, item_id: str) -> str:
    return base64.urlsafe_b64encode(json.dumps([at.isoformat(), item_id]).encode()).decode().rstrip("=")


def _parse_cursor(raw: str) -> tuple[datetime, str]:
    try:
        at, item_id = json.loads(base64.urlsafe_b64decode(raw + "=" * (-len(raw) % 4)))
        return datetime.fromisoformat(at), str(item_id)
    except (ValueError, TypeError) as e:
        raise BadCursor(raw) from e


def item_json(i: Item, sp: Speakers) -> dict[str, Any]:
    return {
        "id": i.id,
        "kind": i.kind.value,
        "key": i.key,
        "state": i.state,
        "statement": sp.render(i.statement),
        "evidence": list(i.evidence),
        "first_ms": i.first_ms,
        "last_ms": i.last_ms,
        "assignee_id": i.assignee_id,
        "assignee": sp.tag(i.assignee_id) if i.assignee_id else None,
        "due_phrase": i.due_phrase,
        "supersedes_id": i.supersedes_id,
        "confirmed": i.confirmed,
        "done": i.done,
        "version": i.version,
    }


class Notes:
    def __init__(self, *, store: Store, asker: Asker, access: AccessCheck) -> None:
        self._store, self._asker, self._access = store, asker, access

    async def report(self, a: Access) -> dict[str, Any]:
        s = a.session
        sp = await self._asker.speakers(s.id)
        items = await self._asker.visible_items(a)
        out: dict[str, Any] = {
            "session": session_json(s, me=a.user_id),
            "access": {
                "scope": "FULL" if a.intervals is None else "PRESENT_ONLY",
                "summary_visible": a.full,
                "can_manage": a.can_manage,
                "intervals": [{"from_ms": i.from_ms, "to_ms": i.to_ms} for i in a.intervals or ()],
            },
            "participants": [
                {"user_id": u, "label": label, "name": sp.names.get(u)} for u, label in sp.label_of.items()
            ],
            "items": [item_json(i, sp) for i in items],
            "report": None,
        }
        r = await self._store.report(s.id)
        if r is not None:
            content = dict(r["content"])
            if not a.full:
                content["summary"] = None
                content["summary_cited"] = []
            elif content.get("summary"):
                content["summary"] = sp.render(str(content["summary"]))
            content["chapters"] = [
                {**c, "notes": sp.render(str(c.get("notes") or ""))}
                for c in content.get("chapters") or []
                if a.sees(int(c["start_ms"]), int(c["end_ms"]))
            ]
            # Item ids the summary cites, limited to the items this reader sees.
            seen = {i.id for i in items}
            content["citations"] = {k: v for k, v in (content.get("citations") or {}).items() if v in seen}
            out["report"] = {**r, "content": content}
        if s.status in DONE or s.status in LIVE or a.can_manage:
            out["coverage"] = await self._store.coverage(s.id)
            out["gaps"] = [g for g in await self._store.gaps(s.id) if a.sees(g["start_ms"], g["end_ms"])]
        return out

    async def transcript(self, a: Access, *, from_ms: int, limit: int) -> dict[str, Any]:
        sp = await self._asker.speakers(a.session.id)
        rows = await self._store.segments(a.session.id, from_ms=from_ms, limit=limit + 1)
        more = len(rows) > limit
        rows = rows[:limit]
        return {
            "segments": [
                {
                    "segment_id": r.segment_id,
                    "participant_id": r.participant_id,
                    "speaker": sp.tag(r.participant_id),
                    "start_ms": r.start_ms,
                    "end_ms": r.end_ms,
                    "language": r.language,
                    "text": r.text,
                }
                for r in rows
                if a.sees(r.start_ms, r.end_ms)
            ],
            "next_from_ms": rows[-1].start_ms + 1 if more and rows else None,
        }

    async def confirm(
        self,
        a: Access,
        item_id: str,
        *,
        to_state: str,
        expected_version: int,
        assignee_id: str | None,
        traceparent: str | None,
    ) -> dict[str, Any]:
        s = a.session
        if s.status not in DONE and s.status not in LIVE:
            raise NotReady(s.id)
        visible = {i.id: i for i in await self._asker.visible_items(a)}
        item = visible.get(item_id)
        if item is None:
            raise ItemNotFound(item_id)
        if not user_move(item, to_state):
            raise InvalidMove(to_state)
        participants = await self._store.participants(s.id)
        if not may_decide(
            item,
            to_state,
            user_id=a.user_id,
            can_manage=a.can_manage,
            participant=a.user_id in participants,
            assignee_id=assignee_id,
        ):
            raise DecisionForbidden(item_id)
        if assignee_id is not None and (item.kind != Kind.ACTION or assignee_id not in participants):
            raise NotAParticipant(assignee_id)
        events: list[OutboxEvent] = []
        final_assignee = assignee_id or item.assignee_id
        if item.kind == Kind.ACTION and to_state == "CONFIRMED" and final_assignee:
            events.append(
                OutboxEvent(
                    "voice_memory.action_item.confirmed",
                    s.community_id,
                    s.channel_id,
                    {
                        "session_id": s.id,
                        "item_id": item.id,
                        "assignee_id": final_assignee,
                        "confirmed_by": a.user_id,
                    },
                )
            )
        updated = await self._store.confirm_item(
            s.id,
            item_id,
            expected_version=expected_version,
            to_state=to_state,
            actor_id=a.user_id,
            assignee_id=assignee_id,
            events=events,
            traceparent=traceparent,
        )
        if updated is None:
            raise SessionConflict(item_id)
        return item_json(updated, await self._asker.speakers(s.id))

    # ---- follow-up of confirmed action items (owner decision 2026-12-03) ---------
    async def set_done(self, a: Access, item_id: str, *, done: bool, expected_version: int) -> dict[str, Any]:
        visible = {i.id: i for i in await self._asker.visible_items(a)}
        item = visible.get(item_id)
        if item is None:
            raise ItemNotFound(item_id)
        if not can_track(item, a.user_id):
            raise NotTrackable(item_id)
        updated = await self._store.set_done(
            a.session.id, item_id, expected_version=expected_version, actor_id=a.user_id, done=done
        )
        if updated is None:
            raise SessionConflict(item_id)
        return item_json(updated, await self._asker.speakers(a.session.id))

    async def my_actions(self, user_id: str, *, done: bool, limit: int, cursor: str | None) -> dict[str, Any]:
        """Action items assigned to the user across meetings. Each meeting's
        access policy is applied again (presence window, channel access now):
        an item the user can no longer see in that meeting is left out."""
        before = _parse_cursor(cursor) if cursor else None
        rows = await self._store.assigned_actions(user_id, done=done, limit=limit + 1, before=before)
        more = len(rows) > limit
        rows = rows[:limit]
        seen: dict[str, tuple[set[str], Any] | None] = {}
        out: list[dict[str, Any]] = []
        for r in rows:
            sid = str(r["session_id"])
            if sid not in seen:
                try:
                    a = await self._access(user_id, sid)
                    seen[sid] = ({i.id for i in await self._asker.visible_items(a)}, await self._asker.speakers(sid))
                except (SessionGone, AccessDenied):
                    seen[sid] = None
            entry = seen[sid]
            if entry is None or str(r["id"]) not in entry[0]:
                continue
            out.append(
                {
                    **item_json(item_from_row(r), entry[1]),
                    "session": {
                        "id": sid,
                        "channel_id": str(r["channel_id"]),
                        "community_id": str(r["community_id"]),
                        "title": r["title"],
                        "started_at": r["started_at"].isoformat() if r["started_at"] else None,
                    },
                    "confirmed_at": r["confirmed_at"].isoformat(),
                }
            )
        last = rows[-1] if rows else None
        return {
            "items": out,
            "next_cursor": _cursor(last["confirmed_at"], str(last["id"])) if more and last else None,
        }

    async def briefing(self, a: Access, language: str | None = None) -> tuple[str, str]:
        """The spoken briefing: title, the summary when this reader may see it,
        then open decisions and action items. Built only from what `report`
        shows this reader. Returns (text, language)."""
        rep = await self.report(a)
        content = (rep["report"] or {}).get("content") or {}
        summary = _CITE.sub("", str(content.get("summary") or "")).strip()
        live = [i for i in rep["items"] if i["state"] not in _CLOSED and not i.get("done")]
        decisions = [i["statement"] for i in live if i["kind"] == "DECISION"]
        actions = [i["statement"] for i in live if i["kind"] == "ACTION"]
        lang = language or guess(" ".join([summary, *decisions, *actions]), default="vi")
        lb = _LABELS.get(lang, _LABELS["en"])
        title = str(content.get("title") or a.session.title or lb["untitled"])
        parts = [
            title,
            summary,
            *(f"{lb['decision']}: {d}" for d in decisions),
            *(f"{lb['action']}: {x}" for x in actions),
        ]
        return ". ".join(p.rstrip(". ") for p in parts if p), lang
