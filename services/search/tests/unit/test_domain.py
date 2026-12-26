from __future__ import annotations

from datetime import UTC, datetime, timedelta

from search.domain.chunking import ExistingChunk, Line, build_windows, plan_rebuild, render_line
from search.domain.fusion import rrf
from search.domain.highlight import HL_POST, HL_PRE, plain_snippet, segments
from search.domain.timeparse import parse_time_range

T0 = datetime(2026, 11, 20, 9, 0, tzinfo=UTC)


def _line(seq: int, minutes: float, body: str = "hello", thread: str | None = None) -> Line:
    return Line(
        message_id=f"m{seq}",
        seq=seq,
        author_id="abcd1234",
        body=body,
        created_at=T0 + timedelta(minutes=minutes),
        thread_root_id=thread,
    )


def test_windows_split_on_gap_and_size_and_thread() -> None:
    lines = [_line(i, i) for i in range(1, 6)]  # 1-min gaps
    lines += [_line(6, 30)]  # 25-min gap → new window
    lines += [_line(7, 31, thread="m2"), _line(8, 32, thread="m2")]  # thread timeline
    windows = build_windows("idx", "ch", lines)
    spans = [(w.seq_from, w.seq_to, w.thread_root_id) for w in windows]
    assert spans == [(1, 5, None), (6, 6, None), (7, 8, "m2")]
    assert windows[0].text.startswith("2026-11-20\n[09:01] u:abcd: hello")


def test_windows_cap_messages_and_tokens() -> None:
    many = [_line(i, i * 0.1) for i in range(1, 70)]
    assert all(len(w.message_ids) <= 30 for w in build_windows("idx", "ch", many))
    long = [_line(i, i * 0.1, body="từ " * 200) for i in range(1, 4)]
    assert len(build_windows("idx", "ch", long)) == 3


def test_windows_are_deterministic_and_skip_empty() -> None:
    lines = [_line(1, 0), _line(2, 1, body="   "), _line(3, 2)]
    a = build_windows("idx", "ch", lines)
    b = build_windows("idx", "ch", list(reversed(lines)))
    assert [w.chunk_id for w in a] == [w.chunk_id for w in b]
    assert a[0].message_ids == ("m1", "m3")
    assert a[0].content_hash == b[0].content_hash


def test_plan_rebuild_skips_unchanged_windows() -> None:
    old = build_windows("idx", "ch", [_line(1, 0), _line(2, 1)])
    new = build_windows("idx", "ch", [_line(1, 0), _line(2, 1), _line(3, 40)])
    existing = [ExistingChunk(c.chunk_id, c.seq_from, c.seq_to, c.content_hash) for c in old]
    existing.append(ExistingChunk("gone", 9, 9, b"x"))
    plan = plan_rebuild(new, existing)
    assert plan.keep == [old[0].chunk_id]
    assert [c.seq_from for c in plan.upsert] == [3]
    assert plan.delete == ["gone"]


def test_render_line_has_no_names() -> None:
    assert render_line(_line(1, 0, body="a\n b")) == "[09:00] u:abcd: a b"


def test_rrf_prefers_items_in_both_lists() -> None:
    fused = rrf(["a", "b", "c"], ["c", "d"])
    assert fused[0][0] == "c"
    assert {k for k, _ in fused} == {"a", "b", "c", "d"}


def test_time_phrases_vi_en() -> None:
    now = datetime(2026, 11, 20, 3, 0, tzinfo=UTC)  # Fri 10:00 in Asia/Ho_Chi_Minh
    tz = "Asia/Ho_Chi_Minh"
    last_week = parse_time_range("Tuần trước nhóm chốt deadline là ngày nào?", now, tz)
    assert last_week is not None
    assert last_week.start.date().isoformat() == "2026-11-09" and last_week.end.date().isoformat() == "2026-11-16"
    y = parse_time_range("what did we decide yesterday", now, tz)
    assert y is not None and y.start.date().isoformat() == "2026-11-19"
    n = parse_time_range("3 ngày qua có gì mới", now, tz)
    assert n is not None and n.start.date().isoformat() == "2026-11-17"
    w = parse_time_range("tóm tắt tuần qua giúp mình", now, tz)
    assert w is not None and w.start.date().isoformat() == "2026-11-13" and w.end == now
    assert parse_time_range("hai tuần qua có gì mới", now, tz) is None
    lm = parse_time_range("tháng trước", now, tz)
    assert lm is not None and lm.start.date().isoformat() == "2026-10-01"
    assert parse_time_range("deadline đồ án", now, tz) is None


def test_highlight_segments_are_plain_text() -> None:
    segs = segments(f"chốt {HL_PRE}deadline{HL_POST} <b>x</b>")
    assert segs == [
        {"text": "chốt ", "hl": False},
        {"text": "deadline", "hl": True},
        {"text": " <b>x</b>", "hl": False},
    ]
    assert plain_snippet("a " * 200, 20).endswith("…")


def test_highlight_drops_unpaired_markers() -> None:
    # Seen on seed data: the fragment began inside a highlight, so only the
    # closing marker of the first term came back.
    segs = segments(f"sếp{HL_POST} {HL_PRE}mới{HL_POST} của em{HL_PRE}")
    assert segs == [
        {"text": "sếp ", "hl": False},
        {"text": "mới", "hl": True},
        {"text": " của em", "hl": False},
    ]
    assert all(HL_PRE not in str(s["text"]) and HL_POST not in str(s["text"]) for s in segs)
