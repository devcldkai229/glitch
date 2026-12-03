"""Unit tests for the offline and read-only WorldSeed tools (no database, no LLM)."""

from __future__ import annotations

import re
import subprocess
from typing import Any

import pytest

from worldseed import golden
from worldseed.accounts import ISSUER_RE
from worldseed.load import ALLOWED_CONTAINERS, Target
from worldseed.report import _bucket
from worldseed.validate import CHECKS


def _fact(
    i: str, at: str, answer: str, *, channel: str = "ch1", kind: str = "price", lang: str = "vi"
) -> dict[str, Any]:
    return {
        "id": i,
        "channel_id": channel,
        "community_idx": 7,
        "effective_at": at,
        "kind": kind,
        "lang": lang,
        "answer": answer,
        "keyword": answer,
        "statement": f"vé xem phim|Giá vé là {answer}.",
        "supersedes": None,
    }


def test_golden_uses_the_latest_fact_and_lists_stale_answers() -> None:
    facts = [_fact("f1", "2026-01-01T00:00:00Z", "50k"), _fact("f2", "2026-02-01T00:00:00Z", "70k")]
    rows = golden.build(facts, {7: "comm-7"}, {"ch1": "ai đi xem không? giá vé là 70K nhé"})
    assert len(rows) == 1
    r = rows[0]
    assert (r["id"], r["answer"], r["stale_answers"], r["community_id"]) == ("f2", "70k", ["50k"], "comm-7")
    assert r["question"] == "Phí vé xem phim là bao nhiêu?"
    assert r["answerable"] is True  # case-insensitive keyword match in the channel text


def test_golden_marks_facts_missing_from_messages_unanswerable() -> None:
    rows = golden.build([_fact("f1", "2026-01-01T00:00:00Z", "50k", lang="en", kind="deadline")], {}, {})
    assert rows[0]["answerable"] is False
    assert rows[0]["question"] == "When is the vé xem phim deadline?"
    assert rows[0]["community_id"] is None


def test_golden_keeps_topics_of_different_channels_apart() -> None:
    rows = golden.build(
        [_fact("a", "2026-01-01T00:00:00Z", "1", channel="x"), _fact("b", "2026-01-02T00:00:00Z", "2", channel="y")],
        {},
        {},
    )
    assert sorted(r["answer"] for r in rows) == ["1", "2"]
    assert all(r["stale_answers"] == [] for r in rows)


def test_validate_checks_are_unique_read_only_counts() -> None:
    names = [c.name for c in CHECKS]
    assert len(names) == len(set(names))
    for c in CHECKS:
        assert c.sql.lstrip().upper().startswith("SELECT COUNT(*)"), c.name
        assert not re.search(r"\b(INSERT|UPDATE|DELETE|DROP|TRUNCATE|ALTER)\b", c.sql.upper()), c.name
    assert [c.name for c in CHECKS if not c.blocking] == ["seed_profiles_unbound"]


def test_target_refuses_containers_outside_the_allowlist() -> None:
    with pytest.raises(SystemExit):
        Target("some-remote-db", "glitch", "glitch")
    assert "glitch-postgres" in ALLOWED_CONTAINERS


def test_target_sends_sql_on_stdin_not_the_command_line(monkeypatch: pytest.MonkeyPatch) -> None:
    seen: dict[str, Any] = {}

    def fake_run(cmd: list[str], **kw: Any) -> subprocess.CompletedProcess[str]:
        seen["cmd"], seen["input"] = cmd, kw.get("input")
        return subprocess.CompletedProcess(cmd, 0, stdout="42\n", stderr="")

    monkeypatch.setattr(subprocess, "run", fake_run)
    long_sql = "select count(*) from t where h in (" + ",".join(f"'{i}'" for i in range(50_000)) + ")"  # noqa: S608 - fixed test data
    assert Target("glitch-postgres", "glitch", "glitch").query(long_sql) == [["42"]]
    assert seen["input"] == long_sql
    assert long_sql not in " ".join(seen["cmd"])  # a 50k-handle preflight overflowed Windows' 32k limit


def test_issuer_pattern_accepts_only_cognito_pools() -> None:
    assert ISSUER_RE.match("https://cognito-idp.ap-southeast-1.amazonaws.com/ap-southeast-1_abc123")
    assert not ISSUER_RE.match("https://seed.glitch.local")
    assert not ISSUER_RE.match("https://cognito-idp.evil.com/x")


@pytest.mark.parametrize(("n", "bucket"), [(0, "<=10"), (10, "<=10"), (11, "<=30"), (400, "<=400"), (401, ">400")])
def test_length_buckets(n: int, bucket: str) -> None:
    assert _bucket(n) == bucket
