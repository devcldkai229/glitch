"""Unit tests for the offline and read-only WorldSeed tools (no database, no LLM)."""

from __future__ import annotations

import re
import subprocess
from typing import Any

import pytest

from worldseed import golden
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


@pytest.mark.parametrize(("n", "bucket"), [(0, "<=10"), (10, "<=10"), (11, "<=30"), (400, "<=400"), (401, ">400")])
def test_length_buckets(n: int, bucket: str) -> None:
    assert _bucket(n) == bucket


def test_read_subs_merges_legacy_json_and_jsonl(tmp_path: Any) -> None:
    import json

    from worldseed.accounts import SUBS_FILE, read_subs

    (tmp_path / "demo-accounts-subs.json").write_text(json.dumps({"a@x.test": "old"}), encoding="utf8")
    (tmp_path / SUBS_FILE).write_text(
        '{"email": "a@x.test", "sub": "new"}\n\n{"email": "b@x.test", "sub": "s2"}\n', encoding="utf8"
    )
    assert read_subs(tmp_path) == {"a@x.test": "new", "b@x.test": "s2"}


def test_subs_keeps_existing_subs_and_uses_profile_ids_for_the_rest(tmp_path: Any) -> None:
    import json
    import uuid

    from worldseed import accounts

    rep = tmp_path / "reports"
    rep.mkdir()
    users = [str(uuid.uuid4()) for _ in range(4)]
    plan = [{"user_id": u, "email": f"u{i}@demo.glitch.test"} for i, u in enumerate(users)]
    plan.append({"user_id": "not-a-uuid'); DROP TABLE x; --", "email": "bad@demo.glitch.test"})
    (rep / "demo-accounts.json").write_text(json.dumps(plan), encoding="utf8")
    cognito_sub = str(uuid.uuid4())
    (rep / accounts.SUBS_FILE).write_text(
        json.dumps({"email": "u0@demo.glitch.test", "sub": cognito_sub})
        + "\n"
        + json.dumps({"email": "u1@demo.glitch.test", "sub": "garbage"})
        + "\n",
        encoding="utf8",
    )
    got = accounts.subs(tmp_path)
    assert (got["planned"], got["kept"], got["added"]) == (5, 1, 3)
    assert "migrate-accounts" in got["next"] and "-dry-run" in got["next"]
    have = accounts.read_subs(rep)
    assert have["u0@demo.glitch.test"] == cognito_sub  # a Cognito-era subject never changes
    assert have["u1@demo.glitch.test"] == users[1]
    assert "bad@demo.glitch.test" not in have
    assert accounts.subs(tmp_path)["added"] == 0  # running again adds nothing


def test_email_for_drops_leading_trailing_and_doubled_dots() -> None:
    from worldseed.accounts import email_for

    assert email_for("charles_gilmore_charles_") == "charles.gilmore.charles@demo.glitch.test"
    assert email_for("_a__b") == "a.b@demo.glitch.test"
    assert email_for("an.nguyen") == "an.nguyen@demo.glitch.test"
