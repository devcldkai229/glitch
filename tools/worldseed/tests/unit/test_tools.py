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


class _RecordingTarget:
    """Stands in for a local Target: records scripts, answers the bound-id query."""

    def __init__(self, bound: list[str]) -> None:
        self.scripts: list[bytes] = []
        self.bound = bound

    def script(self, chunks: Any) -> str:
        self.scripts.append(b"".join(chunks))
        return ""

    def query(self, sql: str) -> list[tuple[str, ...]]:
        return [(u,) for u in self.bound]


def test_read_subs_merges_legacy_json_and_jsonl(tmp_path: Any) -> None:
    import json

    from worldseed.accounts import SUBS_FILE, read_subs

    (tmp_path / "demo-accounts-subs.json").write_text(json.dumps({"a@x.test": "old"}), encoding="utf8")
    (tmp_path / SUBS_FILE).write_text(
        '{"email": "a@x.test", "sub": "new"}\n\n{"email": "b@x.test", "sub": "s2"}\n', encoding="utf8"
    )
    assert read_subs(tmp_path) == {"a@x.test": "new", "b@x.test": "s2"}


def test_bind_batches_and_skips_accounts_without_a_valid_sub(tmp_path: Any, monkeypatch: Any) -> None:
    import json
    import uuid

    from worldseed import accounts

    monkeypatch.setattr(accounts, "BIND_BATCH", 2)
    rep = tmp_path / "reports"
    rep.mkdir()
    users = [str(uuid.uuid4()) for _ in range(5)]
    plan = [{"user_id": u, "email": f"u{i}@demo.glitch.test"} for i, u in enumerate(users)]
    (rep / "demo-accounts.json").write_text(json.dumps(plan), encoding="utf8")
    subs = [{"email": f"u{i}@demo.glitch.test", "sub": str(uuid.uuid4())} for i in range(4)]
    subs[3]["sub"] = "not-a-uuid'); DROP TABLE x; --"
    (rep / accounts.SUBS_FILE).write_text("".join(json.dumps(s) + "\n" for s in subs), encoding="utf8")
    t = _RecordingTarget(bound=users[:3])
    got = accounts.bind(t, tmp_path, "https://cognito-idp.ap-southeast-1.amazonaws.com/ap-southeast-1_abc")  # type: ignore[arg-type]
    assert got == {"bound": 3, "requested": 3, "planned": 5}
    assert len(t.scripts) == 2  # 3 pairs in batches of 2
    assert all(b"DROP TABLE" not in s for s in t.scripts)


def test_email_for_drops_dots_cognito_rejects() -> None:
    from worldseed.accounts import email_for

    assert email_for("charles_gilmore_charles_") == "charles.gilmore.charles@demo.glitch.test"
    assert email_for("_a__b") == "a.b@demo.glitch.test"
    assert email_for("an.nguyen") == "an.nguyen@demo.glitch.test"
