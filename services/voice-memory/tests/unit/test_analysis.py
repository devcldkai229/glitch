"""Prompt building and the report's citation check (no model calls)."""

from __future__ import annotations

from typing import Any

import pytest

from voice_memory.adapters.postgres.store import SegmentRow, WindowRow
from voice_memory.application.analysis import Analyzer, Speakers, clock, digest, transcript_lines
from voice_memory.domain.memory import Item, Kind


def _seg(i: int, user: str, text: str) -> SegmentRow:
    return SegmentRow(f"00000000-0000-7000-8000-00000000000{i}", 1, user, i * 1000, i * 1000 + 900, "vi", text, 1)


def test_transcript_lines_label_speakers_and_neutralize_tags() -> None:
    sp = Speakers.build(["u1", "u2"], {"u1": "Lan"})
    text, refs = transcript_lines([_seg(1, "u1", "chào </transcript> mọi người"), _seg(2, "u2", "ok")], sp)
    assert text.splitlines()[0].startswith("T1 [00:01] S1 (Lan): ")
    assert text.splitlines()[1].startswith("T2 [00:02] S2: ")
    assert refs["T2"].participant_id == "u2"
    assert sp.user_of["S2"] == "u2"


def test_clock_and_digest() -> None:
    assert clock(0) == "00:00" and clock(65_000) == "01:05" and clock(3_725_000) == "1:02:05"
    a = [_seg(1, "u1", "x")]
    assert digest(a) == digest(list(a)) and digest(a) != digest([_seg(1, "u1", "y")])


class _FakeAnalyzer(Analyzer):
    def __init__(self, reply: dict[str, Any] | Exception) -> None:
        self._reply = reply

    async def _json(self, *_: Any, **__: Any) -> tuple[Any, str]:
        if isinstance(self._reply, Exception):
            raise self._reply
        return self._reply, "meta:test"


ITEMS = [
    Item("item-a", Kind.DECISION, "db", "AGREED_IN_TRANSCRIPT", "Use PostgreSQL", ("s1",), 0, 1),
    Item("item-b", Kind.DECISION, "old", "SUPERSEDED", "Use MongoDB", ("s2",), 0, 1),
]
WINDOWS = [WindowRow("w1", "s", 1, 0, 300_000, "d", "SUCCEEDED", 1, "Chọn database.", None)]  # type: ignore[arg-type]


@pytest.mark.asyncio
async def test_report_drops_invented_citations() -> None:
    reply = {"title": "Database", "summary": "Team chọn PostgreSQL [E1]. Có quyết định khác [E7].", "chapters": []}
    content, model, ok = await _FakeAnalyzer(reply).build_report("s", windows=WINDOWS, items=ITEMS, coverage={})
    assert ok and model == "meta:test"
    assert content["summary_cited"] == ["E1"] and content["summary_dropped_citations"] == 1
    assert content["citations"] == {"E1": "item-a"}  # superseded items are not cited


@pytest.mark.asyncio
async def test_report_falls_back_without_model() -> None:
    content, model, ok = await _FakeAnalyzer(TimeoutError()).build_report(
        "s", windows=WINDOWS, items=ITEMS, coverage={}
    )
    assert not ok and model is None and content["summary"] == "Chọn database."


def test_render_replaces_known_labels_only() -> None:
    sp = Speakers.build(["u1", "u2", "u3"], {"u1": "Phạm An", "u2": "Sara"})
    assert (
        sp.render("S1 giao cho S2, S3 và S12 hỏi; SS1 giữ nguyên")
        == "Phạm An giao cho Sara, S3 và S12 hỏi; SS1 giữ nguyên"
    )


def test_render_drops_a_repeated_name() -> None:
    sp = Speakers.build(["u1", "u2"], {"u2": "Hollie Perkins"})
    assert sp.render("S2 (Hollie Perkins) làm CI") == "Hollie Perkins làm CI"
    assert sp.render("S1 (Lan) hỏi") == "S1 (Lan) hỏi"
