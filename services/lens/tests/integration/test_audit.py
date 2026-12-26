"""Lens audit trail against real Postgres (migration 00006): one row per change,
written in the change's transaction; append-only with a 30-day retention
(migration 00007); no private text."""

from __future__ import annotations

import json
import uuid

import asyncpg
import pytest

from glitch_ai.telemetry import bind_context, reset_context
from lens.adapters.postgres.store import Store, VersionConflict


def uid() -> str:
    return str(uuid.uuid4())


async def _rows(store: Store, channel_id: str) -> list[asyncpg.Record]:
    return list(
        await store.pool.fetch(
            "SELECT actor_type, actor_id::text, action, target_type, target_id::text, reason, request_id, details "
            "FROM lens.audit_events WHERE channel_id = $1 ORDER BY id",
            channel_id,
        )
    )


async def test_user_and_system_actions_are_recorded_in_order(store: Store) -> None:
    ch, cid, manager = uid(), uid(), uid()
    token = bind_context(request_id="req-audit-1")
    try:
        await store.put_settings(channel_id=ch, community_id=cid, lens_enabled=True, cloud_for_private=False,
                                 consent_version="v1", actor=manager, if_match=None)  # fmt: skip
    finally:
        reset_context(token)
    url = await store.add_url_source(channel_id=ch, community_id=cid, url="https://docs.example.com/private/x?token=s3",
                                     title="docs.example.com/private/x", granted_by=manager)  # fmt: skip
    gh = await store.add_github_source(channel_id=ch, community_id=cid, installation_id=7, account_login="acme",
                                       repo_id=99, repo_full_name="acme/secret-plans", repo_private=True,
                                       branch="main", path_globs=["**"], sensitivity="PRIVATE",
                                       granted_by=manager)  # fmt: skip
    assert url is not None and gh is not None
    await store.schedule_source(url.id, actor=manager)
    await store.schedule_source(url.id)  # the system's own schedule is not an audited request
    assert await store.remove_source(url.id, "UNBOUND", actor=manager)
    assert await store.remove_source(gh.id, "REVOKED")
    assert not await store.remove_source(gh.id, "REVOKED")  # no change, no row
    await store.purge_batch()
    await store.put_settings(channel_id=ch, community_id=cid, lens_enabled=False, cloud_for_private=False,
                             consent_version="v1", actor=manager, if_match=1)  # fmt: skip

    rows = await _rows(store, ch)
    got = [(r["actor_type"], r["actor_id"], r["action"], r["target_type"], r["reason"]) for r in rows]
    assert got == [
        ("USER", manager, "LENS_ENABLED", "CHANNEL", None),
        ("USER", manager, "SOURCE_ADDED", "SOURCE", None),
        ("USER", manager, "SOURCE_ADDED", "SOURCE", None),
        ("USER", manager, "SYNC_REQUESTED", "SOURCE", None),
        ("USER", manager, "SOURCE_REMOVED", "SOURCE", "UNBOUND"),
        ("SYSTEM", None, "SOURCE_REVOKED", "SOURCE", "REVOKED"),
        ("SYSTEM", None, "SOURCE_PURGED", "SOURCE", "UNBOUND"),
        ("SYSTEM", None, "SOURCE_PURGED", "SOURCE", "REVOKED"),
        ("USER", manager, "LENS_DISABLED", "CHANNEL", None),
    ]
    assert rows[0]["request_id"] == "req-audit-1"  # ties the row to the request's logs and trace
    assert {r["target_id"] for r in rows[1:3]} == {url.id, gh.id}
    url_details = json.loads(rows[1]["details"])
    assert url_details == {"kind": "URL", "sensitivity": "PUBLIC", "host": "docs.example.com"}
    gh_details = json.loads(rows[2]["details"])
    assert gh_details["repo_id"] == 99 and gh_details["kind"] == "GITHUB"
    assert set(gh_details) == {"kind", "sensitivity", "repo_id", "repo_private"}  # allow-list: no installation id
    every = json.dumps([dict(r) for r in rows], default=str)
    for private in ("secret-plans", "/private/", "token=s3", "acme/"):
        assert private not in every  # names, paths and queries never reach the audit


async def test_failed_change_writes_no_audit_row(store: Store) -> None:
    ch, cid, manager = uid(), uid(), uid()
    await store.put_settings(channel_id=ch, community_id=cid, lens_enabled=True, cloud_for_private=False,
                             consent_version="v1", actor=manager, if_match=None)  # fmt: skip
    with pytest.raises(VersionConflict):
        await store.put_settings(channel_id=ch, community_id=cid, lens_enabled=False, cloud_for_private=False,
                                 consent_version="v1", actor=manager, if_match=9)  # fmt: skip
    assert [r["action"] for r in await _rows(store, ch)] == ["LENS_ENABLED"]


async def test_system_disable_and_message_deletion(store: Store) -> None:
    ch1, ch2, cid, manager, msg = uid(), uid(), uid(), uid(), uid()
    for ch in (ch1, ch2):
        await store.put_settings(channel_id=ch, community_id=cid, lens_enabled=True, cloud_for_private=False,
                                 consent_version="v1", actor=manager, if_match=None)  # fmt: skip
    assert await store.add_attachment_source(channel_id=ch1, community_id=cid, asset_id=uid(), title="a.pdf",
                                             sensitivity="PRIVATE", message_id=msg)  # fmt: skip
    assert await store.remove_message_sources([msg]) == 1
    await store.disable_channel(ch1, "CHANNEL_DELETED")
    await store.disable_channel(ch1, "CHANNEL_DELETED")  # already off: no second row
    await store.disable_community(cid)
    a1 = [(r["actor_type"], r["action"], r["reason"]) for r in await _rows(store, ch1)]
    assert a1 == [
        ("USER", "LENS_ENABLED", None),
        ("SYSTEM", "SOURCE_REMOVED", "ASSET_DELETED"),
        ("SYSTEM", "LENS_DISABLED", "CHANNEL_DELETED"),
    ]
    a2 = [(r["actor_type"], r["action"], r["reason"]) for r in await _rows(store, ch2)]
    assert a2 == [("USER", "LENS_ENABLED", None), ("SYSTEM", "LENS_DISABLED", "AI_DISABLED")]


async def test_append_only_and_fresh_rows_kept(store: Store) -> None:
    ch, cid, manager = uid(), uid(), uid()
    await store.put_settings(channel_id=ch, community_id=cid, lens_enabled=True, cloud_for_private=False,
                             consent_version="v1", actor=manager, if_match=None)  # fmt: skip
    with pytest.raises(asyncpg.InsufficientPrivilegeError):
        await store.pool.execute("UPDATE lens.audit_events SET action = 'LENS_DISABLED' WHERE channel_id = $1", ch)
    with pytest.raises(asyncpg.InsufficientPrivilegeError):
        await store.pool.execute("DELETE FROM lens.audit_events WHERE channel_id = $1", ch)
    with pytest.raises(asyncpg.CheckViolationError):  # a user action must name its user
        await store.pool.execute(
            "INSERT INTO lens.audit_events (id, community_id, channel_id, actor_type, action, target_type) "
            "VALUES ($1, $2, $3, 'USER', 'LENS_ENABLED', 'CHANNEL')",
            uid(),
            cid,
            ch,
        )
    await store.janitor()  # a fresh row is inside the retention
    assert len(await _rows(store, ch)) == 1

    page = await store.list_audit(ch, None, 10)
    assert [(e.action, e.actor_id) for e in page] == [("LENS_ENABLED", manager)]
    assert await store.list_audit(ch, page[0].id, 10) == []


async def test_retention_deletes_only_rows_past_30_days(store: Store) -> None:
    ch, cid = uid(), uid()
    insert = (
        "INSERT INTO lens.audit_events (id, at, community_id, channel_id, actor_type, action, target_type) "
        "VALUES ($1, now() - make_interval(days => $2), $3, $4, 'SYSTEM', 'LENS_DISABLED', 'CHANNEL')"
    )
    old, young = uid(), uid()
    await store.pool.execute(insert, old, 31, cid, ch)
    await store.pool.execute(insert, young, 29, cid, ch)

    with pytest.raises(asyncpg.InsufficientPrivilegeError):  # inside the retention: still refused
        await store.pool.execute("DELETE FROM lens.audit_events WHERE id = $1", young)
    with pytest.raises(asyncpg.InsufficientPrivilegeError):  # expired rows still cannot be edited
        await store.pool.execute("UPDATE lens.audit_events SET reason = 'x' WHERE id = $1", old)

    assert await store.expire_audit(batch=1) >= 1  # batches until nothing expired is left
    left = [str(r["id"]) for r in await store.pool.fetch("SELECT id FROM lens.audit_events WHERE channel_id = $1", ch)]
    assert left == [young]


async def test_sources_removed_after_lens_was_already_off_are_recorded(store: Store) -> None:
    # A discovery scan claimed while Lens was on can add a source after the switch;
    # removing it later must still leave a row (database review, 2026-12-10).
    ch1, ch2, cid, manager = uid(), uid(), uid(), uid()
    for ch in (ch1, ch2):
        await store.put_settings(channel_id=ch, community_id=cid, lens_enabled=True, cloud_for_private=False,
                                 consent_version="v1", actor=manager, if_match=None)  # fmt: skip
        await store.disable_channel(ch, "LENS_DISABLED")
        assert await store.add_attachment_source(channel_id=ch, community_id=cid, asset_id=uid(), title="late.pdf",
                                                 sensitivity="PRIVATE")  # fmt: skip
    assert await store.disable_channel(ch1, "AI_DISABLED") == 1
    assert await store.disable_community(cid) == 1  # only ch2's straggler is left
    for ch in (ch1, ch2):
        last = (await _rows(store, ch))[-1]
        assert (last["actor_type"], last["action"], last["target_type"], last["reason"]) == (
            "SYSTEM",
            "SOURCE_REMOVED",
            "CHANNEL",
            "AI_DISABLED",
        )
        assert json.loads(last["details"]) == {"sources_removed": 1}


async def test_truncate_is_refused(store: Store) -> None:
    with pytest.raises(asyncpg.InsufficientPrivilegeError):
        await store.pool.execute("TRUNCATE lens.audit_events")
