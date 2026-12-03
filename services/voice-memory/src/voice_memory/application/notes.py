"""Reading and confirming meeting notes (AI-11 §8, §10).

Every view is cut to what the reader may see (Access): transcript lines and
items inside their presence intervals, the meeting-wide summary only when
they cover the meeting or it was published. Confirmations are a person's
decision, compare-and-set on the item version, recorded with who and when;
a confirmed action item with an assignee emits (ids only, never meeting text)
`voice_memory.action_item.confirmed` through the outbox.
"""

from __future__ import annotations

from typing import Any

from voice_memory.adapters.postgres.store import OutboxEvent, SessionConflict, Store
from voice_memory.application.analysis import Speakers
from voice_memory.application.ask import Asker
from voice_memory.application.sessions import Access, NotReady, session_json
from voice_memory.domain.memory import Item, Kind, user_move
from voice_memory.domain.session import DONE, LIVE


class ItemNotFound(Exception):
    """ITEM_NOT_FOUND."""


class InvalidMove(Exception):
    """INVALID_TRANSITION: the item is not in a state this move applies to."""


class NotAParticipant(Exception):
    """ASSIGNEE_INVALID: an action item can only be assigned to a participant."""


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
        "version": i.version,
    }


class Notes:
    def __init__(self, *, store: Store, asker: Asker) -> None:
        self._store, self._asker = store, asker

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
        if assignee_id is not None and (
            item.kind != Kind.ACTION or assignee_id not in await self._store.participants(s.id)
        ):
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
