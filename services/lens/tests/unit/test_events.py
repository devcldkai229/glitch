"""S1: domain events drive Lens. Each batch is a few set-based store calls,
revocations go first, bad ids and DMs are ignored, redelivery is harmless."""

from __future__ import annotations

from typing import Any

from glitch_ai.events.sqs import EventEnvelope, Received
from lens.adapters.postgres.store import ChannelSettings
from lens.application.events import LensEvents
from tests.unit.fakes import FakeStore, uid


def _ev(event_type: str, *, community: str | None = None, channel: str | None = None, **payload: Any) -> Received:
    env = EventEnvelope(
        event_id=uid(),
        event_type=event_type,
        community_id=community,
        channel_id=channel,
        occurred_at="2026-12-10T00:00:00Z",
        payload=payload,
    )
    return Received(message_id=uid(), receipt="r", envelope=env)


def _world() -> tuple[str, str, FakeStore, LensEvents]:
    cid, ch = uid(), uid()
    store = FakeStore()
    store.settings[ch] = ChannelSettings(ch, cid, True, False, "v", 1)
    return cid, ch, store, LensEvents(store=store)  # type: ignore[arg-type]


async def test_new_attachment_nudges_the_channel_scan_once() -> None:
    cid, ch, store, ev = _world()
    batch = [
        _ev("message.created", community=cid, channel=ch, attachment_ids=[uid()]),
        _ev("message.created", community=cid, channel=ch, attachment_ids=[uid()]),
        _ev("message.created", community=cid, channel=ch, attachment_ids=[]),  # text only
        _ev("message.created", channel=uid(), attachment_ids=[uid()]),  # a DM: no community
    ]
    done = await ev.handle(batch)
    assert done == {r.message_id for r in batch}
    assert store.nudged == [ch]


async def test_deleted_message_stops_its_files_at_once() -> None:
    cid, ch, store, ev = _world()
    mid = uid()
    await store.add_attachment_source(
        channel_id=ch, community_id=cid, asset_id="a1", title="spec.pdf", sensitivity="PRIVATE", message_id=mid
    )
    [sid] = store.sources
    await ev.handle([_ev("message.deleted", community=cid, channel=ch, id=mid, seq=4)])
    assert store.removed == [(sid, "ASSET_DELETED")]
    await ev.handle([_ev("message.deleted", community=cid, channel=ch, id=mid, seq=4)])  # redelivered
    assert store.removed == [(sid, "ASSET_DELETED")]


async def test_lifecycle_events_turn_lens_off_and_skip_the_nudge() -> None:
    cid, ch, store, ev = _world()
    other = uid()
    await ev.handle(
        [
            _ev("message.created", community=cid, channel=ch, attachment_ids=[uid()]),
            _ev("channel.deleted", community=cid, channel=ch),
            _ev("community.deleting", community=other),
            _ev("message.author_purged", community=cid, channel=ch, author_id=uid(), count=3),
        ]
    )
    assert store.channel_disabled == [(other, "AI_DISABLED"), (ch, "AI_DISABLED")]
    assert store.nudged == [] and store.rechecked == []


async def test_ai_settings_change_rechecks_the_community_and_purge_rechecks_files() -> None:
    cid, ch, store, ev = _world()
    await ev.handle(
        [
            _ev("community.ai_settings_changed", community=cid),
            _ev("message.author_purged", community=cid, channel=ch, author_id=uid(), count=2),
        ]
    )
    assert store.community_nudged == [cid] and store.rechecked == [ch]


async def test_bad_ids_and_unknown_types_are_ignored() -> None:
    _, _, store, ev = _world()
    await ev.handle(
        [
            _ev("message.created", community="x' OR 1=1", channel="nope", attachment_ids=["a"]),
            _ev("message.deleted", id="not-a-uuid"),
            _ev("member.joined", community=uid()),
        ]
    )
    assert (store.nudged, store.removed, store.channel_disabled) == ([], [], [])
