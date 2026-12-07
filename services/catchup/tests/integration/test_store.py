from __future__ import annotations

import asyncio
import uuid
from datetime import date, time

import pytest

from catchup.adapters.postgres.store import DailyRun, Store, VersionConflict


def uid() -> str:
    return str(uuid.uuid4())


def seg_args(ch: str, cid: str, *, closed: bool, text: str, ttl_s: int = 3600) -> dict[str, object]:
    return {
        "channel_id": ch,
        "segment_no": 0,
        "prompt_version": "catchup.segment@v1",
        "community_id": cid,
        "seq_from": 1,
        "seq_to": 50 if closed else 20,
        "is_closed": closed,
        "summary": {"quiet": False, "items": [{"kind": "decision", "text": text, "message_ids": ["m1"]}]},
        "meta": {"pinned": []},
        "source_hash": b"\x01" * 32,
        "model_id": "fake",
        "ttl_s": ttl_s,
    }


async def test_closed_segment_is_never_replaced(store: Store) -> None:
    ch, cid = uid(), uid()
    await store.put_segment(**seg_args(ch, cid, closed=False, text="open"))  # type: ignore[arg-type]
    await store.put_segment(**seg_args(ch, cid, closed=True, text="closed"))  # type: ignore[arg-type]
    await store.put_segment(**seg_args(ch, cid, closed=False, text="late open"))  # type: ignore[arg-type]
    got = (await store.segments(ch, [0, 1], "catchup.segment@v1"))[0]
    assert got.is_closed and got.summary["items"][0]["text"] == "closed" and got.seq_to == 50
    assert await store.missing_closed(ch, [0, 1], "catchup.segment@v1") == [1]
    assert await store.segments(ch, [0], "catchup.segment@v2") == {}


async def test_digest_upsert_keeps_its_id(store: Store) -> None:
    user, cid = uid(), uid()
    common = {
        "user_id": user,
        "community_id": cid,
        "kind": "ON_DEMAND",
        "rhash": b"\x02" * 32,
        "model_id": "fake",
        "prompt_version": "catchup.compose@v1",
        "input_tokens": 10,
        "output_tokens": 5,
        "ttl_s": 3600,
    }
    first = await store.save_digest(digest_id=uid(), payload={"n": 1}, **common)  # type: ignore[arg-type]
    second = await store.save_digest(digest_id=uid(), payload={"n": 2}, **common)  # type: ignore[arg-type]
    assert second.id == first.id and second.payload == {"n": 2}
    cached = await store.cached_digest(user, cid, "ON_DEMAND", b"\x02" * 32)
    assert cached is not None and cached.id == first.id
    assert [d.id for d in await store.digests_by_ids([first.id, uid()])] == [first.id]
    await store.record_feedback(first.id, user, -1, "MISSED_IMPORTANT")
    await store.record_feedback(first.id, user, 1, None)  # one row per user, updated
    n = await store.pool.fetchval("SELECT count(*) FROM catchup.digest_feedback")
    assert n == 1


async def test_settings_compare_and_set(store: Store) -> None:
    user = uid()
    assert (await store.get_settings(user)).version == 0
    kw = {"daily_enabled": True, "delivery_local_time": time(7, 30), "timezone": "UTC", "language": "en"}
    s1 = await store.put_settings(user, expected_version=None, **kw)  # type: ignore[arg-type]
    assert s1.version == 1 and s1.daily_enabled
    with pytest.raises(VersionConflict):
        await store.put_settings(user, expected_version=7, **kw)  # type: ignore[arg-type]
    s2 = await store.put_settings(user, expected_version=1, **{**kw, "language": "vi"})  # type: ignore[arg-type]
    assert s2.version == 2 and s2.language == "vi"
    with pytest.raises(VersionConflict):
        await store.put_settings(user, expected_version=None, **kw)  # type: ignore[arg-type]


async def test_open_stamp_then_first_save(store: Store) -> None:
    user, c1, c2 = uid(), uid(), uid()
    await store.touch_open(user, [c1, c2])
    await store.touch_open(user, [c1])
    s = await store.get_settings(user)
    assert s.last_opened_at is not None and s.version == 1 and not s.daily_enabled
    assert set(await store.user_communities(user)) == {c1, c2}
    assert (await store.user_communities(user))[0] == c1  # most recent first
    assert set(await store.recent_communities()) >= {c1, c2}
    # The open stamp's default row does not block the user's first save.
    saved = await store.put_settings(
        user, daily_enabled=True, delivery_local_time=time(8, 0), timezone="UTC", language="vi", expected_version=None
    )
    assert saved.version == 2 and saved.daily_enabled


async def test_daily_schedule_claim_and_finish(store: Store) -> None:
    user = uid()
    await store.touch_open(user, [uid()])
    now_utc = await store.pool.fetchval("SELECT (now() AT TIME ZONE 'UTC')::time")
    slot = time(now_utc.hour, (now_utc.minute // 15) * 15)
    if slot > time(23, 45):
        pytest.skip("past the last delivery slot")
    await store.put_settings(
        user, daily_enabled=True, delivery_local_time=slot, timezone="UTC", language="en", expected_version=None
    )
    assert await store.schedule_daily() == 1
    assert await store.schedule_daily() == 0  # idempotent per (user, local_date)

    a, b = await asyncio.gather(store.claim_daily(), store.claim_daily())
    claimed = a + b
    assert len(claimed) == 1 and claimed[0].attempts == 1  # SKIP LOCKED + lease: one claimer
    assert await store.claim_daily() == []  # leased

    run = claimed[0]
    event = {"id": uid(), "event_type": "catchup.digest_ready", "community_id": uid(), "payload": {"user_id": user}}
    await store.finish_daily(run, "DONE", [], event)
    await store.finish_daily(run, "DONE", [], {**event, "id": uid()})  # already closed: no second event
    assert await store.outbox_pending() == 1
    got = await store.daily_run(user, run.local_date)
    assert got is not None and got.state == "DONE"

    (row,) = await store.outbox_batch()
    await store.outbox_retry(row["id"], 60)
    assert await store.outbox_batch() == []  # backed off
    await store.outbox_done(row["id"])
    assert await store.outbox_pending() == 0


async def test_release_puts_the_run_back_later(store: Store) -> None:
    user = uid()
    await store.pool.execute(
        "INSERT INTO catchup.daily_runs (user_id, local_date, state) VALUES ($1, $2, 'PENDING')",
        uuid.UUID(user),
        date(2026, 12, 7),
    )
    (run,) = await store.claim_daily()
    await store.release_daily(run)
    assert await store.claim_daily() == []
    assert isinstance(await store.daily_run(user, date(2026, 12, 7)), DailyRun)


async def test_purge_and_janitor(store: Store) -> None:
    ch, cid, other = uid(), uid(), uid()
    await store.put_segment(**seg_args(ch, cid, closed=True, text="x"))  # type: ignore[arg-type]
    await store.put_segment(**{**seg_args(uid(), other, closed=True, text="y"), "ttl_s": 0})  # type: ignore[arg-type]
    assert await store.purge_community(cid) == 1
    assert await store.janitor() >= 1  # the expired one
    assert await store.pool.fetchval("SELECT count(*) FROM catchup.segment_summaries") == 0
