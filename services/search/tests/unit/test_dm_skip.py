"""GL-ADR-031: 1:1 DMs are never indexed (no community, no ACL, no AI use)."""

from __future__ import annotations

from typing import Any

from glitch_ai.events.sqs import EventEnvelope, Received
from search.application.indexer import Indexer


def _received(event_type: str, payload: dict[str, Any]) -> Received:
    env = EventEnvelope(
        event_id="01a30000-0000-7000-8000-0000000000aa",
        event_type=event_type,
        occurred_at="2026-11-27T10:00:00Z",
        channel_id=payload.get("channel_id"),
        payload=payload,
    )
    return Received(message_id="m1", receipt="r1", envelope=env)


DM = "01a30000-0000-7000-8000-0000000000d1"


def test_dm_message_created_is_skipped() -> None:
    ix = Indexer(None, None, None)  # type: ignore[arg-type]  # _decide touches no I/O
    r = _received(
        "message.created",
        {
            "id": "01a30000-0000-7000-8000-0000000000e1",
            "channel_id": DM,
            "direct_conversation_id": DM,
            "author_id": "01a30000-0000-7000-8000-0000000000f1",
            "body": "private",
            "seq": 1,
        },
    )
    assert ix._decide(r, {}, {}) is None


def test_dm_edit_without_community_is_skipped() -> None:
    ix = Indexer(None, None, None)  # type: ignore[arg-type]
    r = _received(
        "message.edited",
        {
            "id": "01a30000-0000-7000-8000-0000000000e1",
            "channel_id": DM,
            "community_id": None,
            "body": "still private",
            "content_revision": 2,
            "seq": 1,
        },
    )
    assert ix._decide(r, {}, {}) is None


def test_community_message_is_indexed() -> None:
    ix = Indexer(None, None, None)  # type: ignore[arg-type]
    r = _received(
        "message.created",
        {
            "id": "01a30000-0000-7000-8000-0000000000e2",
            "channel_id": DM,
            "community_id": "01a30000-0000-7000-8000-0000000000c1",
            "body": "public",
            "seq": 3,
        },
    )
    op = ix._decide(r, {}, {})
    assert op is not None and op.es_ops
