"""Training data: scrubbing, splits, the label join and the retrieval set."""

from __future__ import annotations

import json
from pathlib import Path
from typing import Any

import pytest

from worldseed import train_export as ex
from worldseed import train_write as tw
from worldseed.shards import read_rows, write_all


def test_scrub_removes_reachable_contacts() -> None:
    out = tw.scrub("gọi 0912 345 678 hoặc a.b@gmail.com, vào https://win88.vip.com/ref?x=1 nha")
    assert "0912" not in out and "gmail" not in out and "win88" not in out
    assert ".example" in out and out.endswith("nha")


def test_key_ignores_case_accents_digits() -> None:
    assert tw.key("Trả lời 20 tin!") == tw.key("tra loi 5 TIN")


def test_moderation_shares_cover_every_label() -> None:
    assert sum(v[0] for v in tw.MODERATION.values()) == pytest.approx(1.0)
    assert set(tw.EXAMPLES) == set(tw.MODERATION)


def test_split_is_stable_and_roughly_80_10_10() -> None:
    got = [ex.split_of(f"community-{i}") for i in range(4000)]
    assert got == [ex.split_of(f"community-{i}") for i in range(4000)]
    assert 0.76 < got.count("train") / 4000 < 0.84
    assert got.count("val") and got.count("test")


def _msg(mid: str, text: str | None, comm: str = "c1", ch: str = "ch1") -> dict[str, Any]:
    return {"id": mid, "body_text": text, "community_id": comm, "channel_id": ch}


def test_join_survives_a_different_order_and_missing_rows(tmp_path: Path) -> None:
    op = tmp_path / "operational"
    write_all(op / "labels", "messages", [{"message_id": x} for x in ("a", "c", "gone", "b")])
    write_all(op / "messaging", "messages", [_msg(x, x) for x in ("a", "b", "c")])
    assert [(lab["message_id"], m["id"]) for lab, m in ex.joined(tmp_path)] == [("a", "a"), ("c", "c"), ("b", "b")]


def test_retrieval_marks_questions_without_evidence(tmp_path: Path) -> None:
    w = tmp_path / "X1"
    base = {"lang": "vi", "kind": "price", "effective_at": "2026-01-01", "community_idx": 0, "channel_id": "ch1"}
    facts = [
        {**base, "id": "f1", "statement": "áo nhóm|Áo nhóm giá 250k", "answer": "250k", "keyword": "250k"},
        {**base, "id": "f2", "statement": "vé xe|Vé xe 90k", "answer": "90k", "keyword": "90k"},
    ]
    write_all(w / "world", "facts", facts)
    write_all(w / "world", "communities", [{"idx": 0, "id": "c1"}])
    rows = [_msg("m1", "Áo nhóm giá 250k"), _msg("m2", "tối nay trời mưa to quá mọi người ơi"), _msg("m3", None)]
    write_all(w / "operational" / "messaging", "messages", rows)
    home = tmp_path / "out"
    res = ex.retrieval(tmp_path, home, lambda _: None)
    assert res["total"] == 10
    got = [r for s in ex.SPLITS for r in read_rows(home / "retrieval_qa", s)]
    assert {r["answerable"] for r in got if r["fact_id"] == "f1"} == {True}
    assert {r["answerable"] for r in got if r["fact_id"] == "f2"} == {False}
    assert all(p["id"] == "m1" for r in got for p in r["positives"])
    assert all(n["id"] == "m2" for r in got for n in r["negatives"])


def test_moderation_keeps_disputed_rows_apart(tmp_path: Path) -> None:
    raw = tmp_path / "raw"
    raw.mkdir()
    rows = [
        {"text": "thằng ngu", "label": "insult", "judge": "insult", "batch": "1", "lang": "vi"},
        {"text": "xem giúp mình", "label": "spam", "judge": "ok", "batch": "2", "lang": "vi"},
    ]
    (raw / "moderation.jsonl").write_text("\n".join(json.dumps(r) for r in rows) + '\n{"torn', encoding="utf8")
    res = ex.moderation(tmp_path / "out", raw, lambda _: None)
    assert (res["total"], res["disputed"]) == (1, 1)
    assert res["by"]["label"] == {"insult": 1}


def test_audience_prefers_the_topic_and_never_the_author() -> None:
    from worldseed.core import rng
    from worldseed.taste import Crowd, audience

    weight = [1.0] * 1000
    topical = Crowd(list(range(50)), weight)
    rest = Crowd(list(range(1000)), weight)
    got = audience(rng(1), 400, 7, topical, [900, 901], rest, 1000)
    assert 7 not in got
    assert len([x for x in got if x < 50]) >= 45  # 5% of the people, nearly all of them reached
    assert {900, 901} <= got


def test_worlds_skips_the_unloaded_pilot(tmp_path: Path) -> None:
    for name in ("M", "S", "X4"):
        (tmp_path / name / "operational" / "labels").mkdir(parents=True)
        (tmp_path / name / "world").mkdir()
    (tmp_path / "X5" / "world").mkdir(parents=True)  # planned, not built
    assert ex.worlds(tmp_path) == ["M", "X4"]


def test_round_two_has_every_rate() -> None:
    from worldseed.extras import RATES

    assert RATES[1].keys() == RATES[2].keys()
