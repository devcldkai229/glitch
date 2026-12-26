"""Composer, accounts and live-writer rules of the composed worlds."""

import re

from worldseed import composer, live
from worldseed.core import load_profile, rng
from worldseed.extras import new_id
from worldseed.materialize import native_subject

VOICE = {
    "formality": "casual",
    "length": "short",
    "punctuation": "standard",
    "emoji": "rare",
    "diacritics": "standard",
    "code_switching": "rare",
}


def _cast() -> list[dict[str, object]]:
    return [
        {"letter": x, "name": n, "age_band": "18-24", "gender": "x", "voice": VOICE}
        for x, n in (("a", "Nhi"), ("b", "Khoa"), ("c", "An"))
    ]


def _compose(lang: str, label: int) -> list[dict[str, object]]:
    return composer.compose(
        rng(7, "t", lang, label), n=12, lang=lang, topic="gaming.esports", intent="discussion", speakers=_cast()
    )


def test_composer_is_deterministic_and_leaves_no_template_syntax() -> None:
    for lang in ("vi", "en", "bilingual"):
        for k in range(60):
            turns = _compose(lang, k)
            assert turns == _compose(lang, k)
            for t in turns:
                assert str(t["t"]).strip()
                assert not re.search(r"[{}\[\]|]|>>", str(t["t"])), t["t"]
                assert t["s"] in {"a", "b", "c"}


def test_topics_resolve_to_a_pack_in_both_languages() -> None:
    for topic in ("tech.ai", "gaming.esports", "lifestyle.travel"):
        for lang in ("vi", "en"):
            assert composer.pack_for(topic, lang).items


def test_x_profiles_are_composed_with_distinct_seeds_and_subjects() -> None:
    ps = [load_profile(x) for x in ("X1", "X2", "X3")]
    assert all(p.composed for p in ps)
    assert len({p.seed for p in ps}) == 3
    assert len({native_subject(p, 0) for p in ps}) == 3
    assert not load_profile("M").composed


def test_live_sql_escapes_text_and_locks_the_sequence_first() -> None:
    ch = "019eeae9-df64-71a1-b638-bd5544cd13a0"
    sql = live.write_sql(ch, ch, [(ch, ch, ch, "it's; DROP TABLE x --", "2026-12-11T00:00:00Z")])
    assert "'it''s; DROP TABLE x --'" in sql
    assert sql.index("FOR UPDATE") < sql.index("INSERT INTO messaging.messages")
    assert "outbox" not in sql


def test_new_id_is_uuid7_and_time_ordered() -> None:
    from datetime import UTC, datetime, timedelta

    r = rng(1)
    t = datetime(2026, 12, 11, tzinfo=UTC)
    a, b = new_id(t, r), new_id(t + timedelta(milliseconds=2), r)
    assert a[14] == "7" and a[19] in "89ab" and a < b
