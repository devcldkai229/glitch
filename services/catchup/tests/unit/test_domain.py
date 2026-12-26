from __future__ import annotations

from catchup.domain.digest import (
    MAX_LOOKBACK,
    Item,
    apply_compose,
    build_meta,
    fallback_digest,
    filter_payload,
    is_closed,
    ranges_hash,
    rank,
    score_item,
    segment_bounds,
    segment_items,
    segment_no,
    unread_ranges,
)
from tests.unit.fakes import msg, uid


def test_segments_are_fixed_windows_of_fifty() -> None:
    assert segment_no(1) == 0 and segment_no(50) == 0 and segment_no(51) == 1
    assert segment_bounds(40) == (2001, 2050)
    assert is_closed(40, 2050) and not is_closed(42, 2117)
    (r,) = unread_ranges([("c", 2117, 2030)])
    assert r.segments() == [40, 41, 42] and r.count == 87


def test_unread_ranges_skip_read_channels_and_cap_lookback() -> None:
    ranges = unread_ranges([("a", 10, 10), ("b", 2000, 0), ("c", 30, 20)])
    assert [r.channel_id for r in ranges] == ["b", "c"]
    assert ranges[0].count == MAX_LOOKBACK
    assert ranges_hash(ranges) == ranges_hash(list(reversed(ranges)))
    assert ranges_hash(ranges) != ranges_hash(unread_ranges([("b", 2001, 0), ("c", 30, 20)]))


def test_meta_comes_from_code_not_the_model() -> None:
    me, other, ch = uid(), uid(), "ch"
    a = msg(ch, 1, "question for the team", author=me)
    b = msg(ch, 2, f"<@{me}> can you check the ERD?", author=other, reply_to_id=a.id, pinned=True)
    c = msg(ch, 3, "reply in thread", author=other, thread_root_id=a.id)
    gone = msg(ch, 4, None, author=other)
    meta = build_meta([a, b, c, gone], {a.id: me, b.id: other})
    assert meta["mentions"] == {b.id: [me]}
    assert meta["reply_to"] == {b.id: me}
    assert meta["threads"] == {a.id: 1} and meta["pinned"] == [b.id]
    assert meta["seq"][gone.id] == 4

    for_me = Item(ch, "question", "x", [b.id])
    mine = Item(ch, "discussion", "y", [a.id])
    s1, flag1 = score_item(for_me, meta, me, announcement=False)
    s2, flag2 = score_item(mine, meta, me, announcement=False)
    s3, _ = score_item(mine, meta, me, announcement=True)
    assert flag1 and not flag2
    assert s1 > s2 and s3 == s2 + 3.0


def test_reactions_lift_an_item() -> None:
    ch, me = uid(), uid()
    plain, loved = msg(ch, 1, "a", author=uid()), msg(ch, 2, "b", author=uid(), reactions=9)
    meta = build_meta([plain, loved], {})
    assert meta["reactions"] == {loved.id: 9}
    low, _ = score_item(Item(ch, "discussion", "a", [plain.id]), meta, me, announcement=False)
    high, _ = score_item(Item(ch, "discussion", "b", [loved.id]), meta, me, announcement=False)
    assert high > low


def test_compose_keeps_only_known_refs_and_channels_from_items() -> None:
    items = rank([Item("c1", "decision", "Deadline Friday", ["m1"], score=2), Item("c2", "event", "Meetup", ["m2"])])
    assert [i.ref for i in items] == ["S1", "S2"]
    d = apply_compose(
        {
            "highlights": [
                {"title": "Deadline", "why": "all", "refs": ["S1"]},
                {"title": "Invented", "refs": ["S7"]},
                {"title": "No refs", "refs": []},
            ],
            "for_you": [{"text": "You", "refs": ["S2"]}],
            "channels": [
                {
                    "channel_id": "wrong",
                    "bullets": [{"text": "a", "refs": ["S1"]}, {"text": "mixed", "refs": ["S1", "S2"]}],
                }
            ],
        },
        items,
    )
    assert [h["title"] for h in d.highlights] == ["Deadline"] and d.highlights[0]["message_ids"] == ["m1"]
    assert d.for_you[0]["channel_id"] == "c2"
    assert d.channels == [{"channel_id": "c1", "bullets": [{"text": "a", "message_ids": ["m1"]}]}]
    assert d.dropped_refs == 3


def test_segment_items_drop_unknown_refs() -> None:
    items, quiet = segment_items(
        {"quiet": False, "items": [{"kind": "x", "text": "ok", "refs": ["M1"]}, {"text": "bad", "refs": ["M9"]}]},
        {"M1": "m1"},
        "c",
    )
    assert not quiet and [(i.kind, i.message_ids) for i in items] == [("discussion", ["m1"])]
    assert segment_items({"quiet": True, "items": []}, {}, "c") == ([], True)


def test_serving_filter_drops_lost_channels_and_deleted_sources() -> None:
    payload = fallback_digest(
        rank([Item("c1", "decision", "A", ["m1"], score=3), Item("c2", "event", "B", ["m2"], score=2)])
    ).__dict__
    payload = {k: payload[k] for k in ("highlights", "for_you", "channels")}
    payload["covered"] = [{"channel_id": "c1"}, {"channel_id": "c2"}]
    out, share = filter_payload(payload, {"c1"}, set())
    assert [h["channel_id"] for h in out["highlights"]] == ["c1"]
    assert [c["channel_id"] for c in out["channels"]] == ["c1"] and out["covered"] == [{"channel_id": "c1"}]
    assert share == 0.5
    out, share = filter_payload(payload, {"c1", "c2"}, {"m1"})
    assert all("m1" not in h["message_ids"] for h in out["highlights"]) and share == 0.5
