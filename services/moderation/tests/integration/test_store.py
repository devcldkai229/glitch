"""Settings and findings on real Postgres."""

from __future__ import annotations

from datetime import UTC, datetime
from uuid import UUID

import asyncpg
import pytest

from glitch_ai.ids import uuid7
from moderation.adapters.postgres.store import Store, VersionConflict
from moderation.application.ports import Subject
from moderation.domain.policy import Finding, Settings

SPAM = Finding("CLASSIFIER", "spam", 0.97, "HIDE", "bge-m3+softmax.v1")


def subject(community: str, *, author: str | None = None, message: str | None = None, rev: int = 1) -> Subject:
    return Subject(community, uuid7(), message or uuid7(), rev, author or uuid7(), "text", datetime.now(UTC))


async def test_settings_versions(store: Store) -> None:
    c, user = uuid7(), uuid7()
    fresh = await store.settings(c)
    assert (fresh.mode, fresh.version) == ("OFF", 0)
    v1 = await store.put_settings(Settings(c, mode="FLAG", blocked_words=("cấm",)), updated_by=user)
    assert v1.version == 1 and v1.blocked_words == ("cấm",)
    with pytest.raises(VersionConflict):  # someone else saved first
        await store.put_settings(Settings(c, mode="OFF"), updated_by=user)
    v2 = await store.put_settings(Settings(c, mode="AUTO_HIDE", categories=(), version=1), updated_by=user)
    assert v2.version == 2 and v2.categories == ()
    with pytest.raises(VersionConflict):
        await store.put_settings(Settings(c, mode="OFF", version=1), updated_by=user)
    assert (await store.settings(c)).mode == "AUTO_HIDE"


async def test_the_database_refuses_unknown_values(store: Store) -> None:
    with pytest.raises(asyncpg.CheckViolationError):
        await store.put_settings(Settings(uuid7(), categories=("hate",)), updated_by=uuid7())
    with pytest.raises(asyncpg.CheckViolationError):
        await store.add_finding(subject(uuid7()), Finding("RULE", "spam", 1.5, "FLAG"))


async def test_one_finding_per_text_and_the_first_verdict_counts(store: Store) -> None:
    c = uuid7()
    s = subject(c)
    assert await store.add_finding(s, SPAM)
    assert not await store.add_finding(s, SPAM)  # redelivered
    edited = subject(c, message=s.message_id, rev=2)
    assert await store.add_finding(edited, SPAM)
    assert await store.set_outcome(s.message_id, "OVERTURNED", revision=1) == ["CLASSIFIER"]
    assert await store.set_outcome(s.message_id, "UPHELD") == ["CLASSIFIER"]  # only revision 2 was open
    assert await store.set_outcome(s.message_id, "UPHELD") == []
    got = await store.summary(c)
    assert (got.hidden, got.upheld, got.overturned, got.waiting) == (2, 1, 1, 0)


async def test_pages_do_not_skip_or_repeat(store: Store) -> None:
    c = uuid7()
    ids = []
    for _ in range(5):
        s = subject(c)
        await store.add_finding(s, SPAM)
        ids.append(s.message_id)
    await store.add_finding(subject(uuid7()), SPAM)  # another community
    seen: list[str] = []
    before = None
    while rows := await store.findings(c, before, 2):
        seen += [r.message_id for r in rows]
        before = (rows[-1].created_at, rows[-1].id)
    assert seen == ids[::-1]


async def test_erasure_and_retention(store: Store) -> None:
    c, author = uuid7(), uuid7()
    for _ in range(3):
        await store.add_finding(subject(c, author=author), SPAM)
    await store.forget_author(author)
    left = "SELECT count(*) FROM moderation.findings WHERE author_id = $1"
    assert await store.pool.fetchval(left, UUID(author)) == 0
    assert (await store.summary(c)).hidden == 3
    await store.pool.execute("UPDATE moderation.findings SET purge_after = now() - interval '1 day'")
    assert await store.purge(batch=2) == 2 and await store.purge(batch=2) == 1 and await store.purge() == 0
    await store.add_finding(subject(c), SPAM)
    await store.put_settings(Settings(c, mode="FLAG"), updated_by=uuid7())
    await store.forget_community(c)
    assert (await store.settings(c)).version == 0 and (await store.summary(c)).hidden == 0
