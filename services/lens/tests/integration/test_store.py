"""Store against real Postgres: settings CAS and disable, sources, jobs,
artifact versions and outbox, the Q3 purge, chunks for Search."""

from __future__ import annotations

import uuid

import pytest

from lens.adapters.postgres.store import NotFoundError, Store, VersionConflict
from lens.domain.model import Chunk


def uid() -> str:
    return str(uuid.uuid4())


async def _outbox(store: Store) -> list[tuple[str, dict]]:
    import json

    rows = await store.pool.fetch("SELECT event_type, payload FROM lens.outbox ORDER BY created_at, id")
    return [(r["event_type"], json.loads(r["payload"])) for r in rows]


async def test_settings_create_update_and_conflict(store: Store) -> None:
    ch, cid, actor = uid(), uid(), uid()
    s, was = await store.put_settings(channel_id=ch, community_id=cid, lens_enabled=True, cloud_for_private=False,
                                      consent_version="v1", actor=actor, if_match=None)  # fmt: skip
    assert (s.version, s.lens_enabled, was) == (1, True, False)
    with pytest.raises(VersionConflict):
        await store.put_settings(channel_id=ch, community_id=cid, lens_enabled=False, cloud_for_private=False,
                                 consent_version="v1", actor=actor, if_match=None)  # fmt: skip
    with pytest.raises(VersionConflict):
        await store.put_settings(channel_id=ch, community_id=cid, lens_enabled=False, cloud_for_private=False,
                                 consent_version="v1", actor=actor, if_match=5)  # fmt: skip
    s, was = await store.put_settings(channel_id=ch, community_id=cid, lens_enabled=True, cloud_for_private=True,
                                      consent_version="v1", actor=actor, if_match=1)  # fmt: skip
    assert (s.version, s.cloud_for_private, was) == (2, True, True)


async def test_attachment_source_job_artifact_versions_and_purge(store: Store) -> None:
    ch, cid, asset = uid(), uid(), uid()
    await store.put_settings(channel_id=ch, community_id=cid, lens_enabled=True, cloud_for_private=False,
                             consent_version="v1", actor=uid(), if_match=None)  # fmt: skip
    assert await store.channels_to_scan(10, 60) == [(ch, cid, 0)]
    assert await store.channels_to_scan(10, 60) == []  # claimed until the next interval
    assert await store.add_attachment_source(channel_id=ch, community_id=cid, asset_id=asset, title="spec.pdf",
                                             sensitivity="PRIVATE")  # fmt: skip
    assert not await store.add_attachment_source(channel_id=ch, community_id=cid, asset_id=asset, title="spec.pdf",
                                                 sensitivity="PRIVATE")  # fmt: skip
    await store.advance_scan(ch, 42, more=False)
    jobs = await store.lease_jobs("PARSE", 5, 60)
    assert len(jobs) == 1
    assert jobs[0].payload == {"asset_id": asset}
    assert await store.lease_jobs("PARSE", 5, 60) == []  # leased
    sid = jobs[0].source_id
    assert await store.sources_info([sid]) == {}  # PENDING does not serve yet

    v1 = await store.save_artifact(source_id=sid, path="", content_sha256=b"a" * 32, parser="pypdf@1",
                                   title="spec.pdf", commit_sha=None,
                                   chunks=[Chunk(0, "p.1", "one"), Chunk(1, "p.2", "two")])  # fmt: skip
    assert v1 is not None
    assert (v1.version, v1.created) == (1, True)
    same = await store.save_artifact(source_id=sid, path="", content_sha256=b"a" * 32, parser="pypdf@1",
                                     title="spec.pdf", commit_sha=None, chunks=[Chunk(0, "p.1", "one")])  # fmt: skip
    assert same is not None
    assert same.created is False  # same content: no new version, no event
    v2 = await store.save_artifact(source_id=sid, path="", content_sha256=b"b" * 32, parser="pypdf@1",
                                   title="spec.pdf", commit_sha=None, chunks=[Chunk(0, "p.1", "new")])  # fmt: skip
    assert v2 is not None
    assert v2.version == 2
    info = (await store.sources_info([sid]))[sid]
    assert (info["channel_id"], info["kind"], info["sensitivity"]) == (ch, "ATTACHMENT", "PRIVATE")

    meta, chunks = await store.artifact_chunks(v2.artifact_id, 2)
    assert [c.text for c in chunks] == ["new"]
    assert meta["sensitivity"] == "PRIVATE"
    with pytest.raises(VersionConflict):
        await store.artifact_chunks(v1.artifact_id, 1)  # superseded

    events = await _outbox(store)
    assert [e[0] for e in events] == ["lens.artifact.ready", "lens.artifact.ready"]
    assert events[1][1]["supersedes"] == [v1.artifact_id]
    assert events[1][1]["artifact_version"] == 2
    assert all("text" not in json_payload for _, json_payload in events)  # ids only

    # Disabling Lens stops serving in the same transaction; the purge deletes and tells Search.
    s = await store.get_settings(ch)
    assert s is not None
    await store.put_settings(channel_id=ch, community_id=cid, lens_enabled=False, cloud_for_private=False,
                             consent_version="v1", actor=uid(), if_match=s.version)  # fmt: skip
    assert await store.sources_info([sid]) == {}
    assert await store.ask_exclusions(ch) == [(sid, True)]  # stopped: Search must skip it until purged
    with pytest.raises(NotFoundError):
        await store.artifact_chunks(v2.artifact_id, 2)
    ages = await store.purge_batch()
    assert len(ages) == 1
    assert ages[0] < 300
    assert await store.pool.fetchval("SELECT count(*) FROM lens.artifact_chunks") == 0
    assert await store.pool.fetchval("SELECT count(*) FROM lens.jobs") == 0
    removed = (await _outbox(store))[-1]
    assert removed == ("lens.source.removed", {"source_id": sid, "channel_id": ch, "reason": "LENS_DISABLED"})
    assert await store.oldest_removing_age() == 0

    # Re-enabling starts discovery from the beginning.
    s = await store.get_settings(ch)
    assert s is not None
    await store.put_settings(channel_id=ch, community_id=cid, lens_enabled=True, cloud_for_private=False,
                             consent_version="v1", actor=uid(), if_match=s.version)  # fmt: skip
    assert await store.channels_to_scan(10, 60) == [(ch, cid, 0)]


async def test_defer_and_finish_jobs_and_due_checks(store: Store) -> None:
    ch, cid = uid(), uid()
    await store.add_attachment_source(channel_id=ch, community_id=cid, asset_id=uid(), title="a",
                                      sensitivity="PUBLIC")  # fmt: skip
    [job] = await store.lease_jobs("PARSE", 5, 60)
    await store.defer_job(job.id, 0, "budget_exceeded")
    [again] = await store.lease_jobs("PARSE", 5, 60)
    assert again.id == job.id
    assert again.attempts == 1  # a deferral is not a failed attempt
    await store.finish_job(job.id, "DONE")
    assert await store.jobs_pending() == {}
    await store.pool.execute("UPDATE lens.sources SET next_sync_at = now() - interval '1 minute'")
    due = await store.due_attachment_checks(10)
    assert len(due) == 1
    assert await store.due_attachment_checks(10) == []  # pushed an hour ahead


async def test_disable_community_and_listing(store: Store) -> None:
    cid, ch1, ch2 = uid(), uid(), uid()
    for ch in (ch1, ch2):
        await store.put_settings(channel_id=ch, community_id=cid, lens_enabled=True, cloud_for_private=False,
                                 consent_version="v1", actor=uid(), if_match=None)  # fmt: skip
        for _ in range(2):
            await store.add_attachment_source(channel_id=ch, community_id=cid, asset_id=uid(), title="f",
                                              sensitivity="PRIVATE")  # fmt: skip
    page = await store.list_sources(ch1, None, 1)
    rest = await store.list_sources(ch1, page[0].id, 5)
    assert len(page) == 1
    assert len(rest) == 1
    assert await store.source_counts(ch1) == {"ATTACHMENT": 2}
    assert await store.disable_community(cid) == 4
    assert await store.list_sources(ch1, None, 5) == []
    s = await store.get_settings(ch2)
    assert s is not None
    assert s.lens_enabled is False
    assert len(await store.purge_batch(limit=10)) == 4
    assert await store.janitor() >= 0


async def test_github_binding_sync_cycle_and_file_delete_event(store: Store) -> None:
    ch, cid, actor = uid(), uid(), uid()
    kw = {
        "channel_id": ch,
        "community_id": cid,
        "installation_id": 77,
        "account_login": "acme",
        "repo_id": 1001,
        "repo_full_name": "acme/api",
        "repo_private": True,
        "branch": "main",
        "path_globs": ["docs/**"],
        "sensitivity": "PRIVATE",
        "granted_by": actor,
    }
    src = await store.add_github_source(**kw)
    assert src is not None
    assert (src.kind, src.state, src.granted_by) == ("GITHUB", "PENDING", actor)
    assert await store.add_github_source(**kw) is None  # same repo and branch in this channel

    [b] = await store.due_github_sources(5, 600)
    assert (b.id, b.repo_id, b.branch, b.path_globs, b.last_synced_ref) == (src.id, 1001, "main", ("docs/**",), None)
    assert await store.due_github_sources(5, 600) == []  # claimed until the next poll

    for path in ("docs/a.md", "docs/b.md"):
        saved = await store.save_artifact(source_id=src.id, path=path, content_sha256=path.encode().ljust(32, b"0"),
                                          parser="github-text@1", title=path, commit_sha="c1",
                                          chunks=[Chunk(0, "L1-L1", path)])  # fmt: skip
        assert saved is not None
    await store.mark_synced(src.id, "c1", '"etag1"')
    assert sorted(await store.active_paths(src.id)) == ["docs/a.md", "docs/b.md"]
    assert (await store.get_source(src.id)).state == "ACTIVE"  # type: ignore[union-attr]

    assert await store.delete_artifact_paths(src.id, ["docs/b.md", "docs/missing.md"]) == 1
    assert list(await store.active_paths(src.id)) == ["docs/a.md"]
    events = await _outbox(store)
    deleted = [p for t, p in events if t == "lens.artifact.deleted"]
    assert len(deleted) == 1 and len(deleted[0]["artifact_ids"]) == 1
    assert set(deleted[0]) == {"source_id", "channel_id", "artifact_ids"}  # ids only, never paths or text

    await store.defer_source(src.id, 60, "github_unavailable")
    row = await store.pool.fetchrow("SELECT state, error_code, last_synced_ref FROM lens.sources WHERE id = $1", src.id)
    assert (row["state"], row["error_code"], row["last_synced_ref"]) == ("DEFERRED", "github_unavailable", "c1")

    assert await store.schedule_github(repo_ids=[1001], branch="main") == 1
    assert await store.schedule_github(repo_ids=[1001], branch="dev") == 0
    assert await store.schedule_github(installation_id=77) == 1
    [again] = await store.due_github_sources(5, 600)
    assert (again.last_synced_ref, again.etag) == ("c1", '"etag1"')

    assert await store.remove_source(src.id, "REVOKED")
    assert await store.delete_artifact_paths(src.id, ["docs/a.md"]) == 0  # removing: the purge owns it now
    await store.purge_batch()
    removed = [p for t, p in await _outbox(store) if t == "lens.source.removed"]
    assert removed[-1] == {"source_id": src.id, "channel_id": ch, "reason": "REVOKED"}
    inst = await store.pool.fetchval("SELECT account_login FROM lens.github_installations WHERE installation_id = 77")
    assert inst == "acme"


async def test_url_binding_claim_schedule_and_sync_state(store: Store) -> None:
    ch, cid, actor = uid(), uid(), uid()
    src = await store.add_url_source(channel_id=ch, community_id=cid, url="https://docs.example.com/guide",
                                     title="docs.example.com/guide", granted_by=actor)  # fmt: skip
    assert src is not None and (src.kind, src.sensitivity, src.state) == ("URL", "PUBLIC", "PENDING")
    assert await store.add_url_source(channel_id=ch, community_id=cid, url="https://docs.example.com/guide",
                                      title="x", granted_by=actor) is None  # fmt: skip
    [(sid, community, url, etag, lm)] = await store.due_url_sources(5, 86400)
    assert (sid, community, url, etag, lm) == (src.id, cid, "https://docs.example.com/guide", None, None)
    assert await store.due_url_sources(5, 86400) == []
    await store.mark_synced(src.id, "Tue, 01 Dec 2026 00:00:00 GMT", '"e1"')
    await store.schedule_source(src.id)
    [(_, _, _, etag, lm)] = await store.due_url_sources(5, 86400)
    assert (etag, lm) == ('"e1"', "Tue, 01 Dec 2026 00:00:00 GMT")


async def test_asks_history_feedback_and_purge_with_the_channel(store: Store) -> None:
    import hashlib

    ch, cid, asker, other = uid(), uid(), uid(), uid()
    await store.put_settings(channel_id=ch, community_id=cid, lens_enabled=True, cloud_for_private=False,
                             consent_version="v1", actor=asker, if_match=None)  # fmt: skip
    ask_id = uid()
    await store.save_ask(ask_id=ask_id, user_id=asker, channel_id=ch, community_id=cid,
                         question_hash=hashlib.sha256(b"q").digest(), status="ANSWERED", model_scope="local",
                         answer={"ask_id": ask_id, "status": "ANSWERED", "answer_md": "x [E1]"})  # fmt: skip
    assert await store.put_feedback(ask_id=ask_id, user_id=asker, rating=1, reason=None)
    assert await store.put_feedback(ask_id=ask_id, user_id=asker, rating=-1, reason="INACCURATE")  # upsert
    assert not await store.put_feedback(ask_id=ask_id, user_id=other, rating=1, reason=None)
    assert not await store.put_feedback(ask_id=uid(), user_id=asker, rating=1, reason=None)
    row = await store.pool.fetchrow("SELECT rating, reason FROM lens.ask_feedback WHERE ask_id = $1", ask_id)
    assert (row["rating"], row["reason"]) == (-1, "INACCURATE")

    src = await store.add_url_source(channel_id=ch, community_id=cid, url="https://docs.example.com/",
                                     title="docs", granted_by=asker)  # fmt: skip
    assert src is not None
    assert await store.sources_info([src.id]) == {}  # PENDING does not serve yet
    await store.mark_synced(src.id, "", None)
    assert (await store.sources_info([src.id]))[src.id]["url"] == "https://docs.example.com/"

    await store.put_settings(channel_id=ch, community_id=cid, lens_enabled=False, cloud_for_private=False,
                             consent_version="v1", actor=asker, if_match=1)  # fmt: skip
    assert await store.pool.fetchval("SELECT count(*) FROM lens.asks WHERE channel_id = $1", ch) == 0


async def test_event_driven_discovery_and_ask_exclusions(store: Store) -> None:
    """S1 (events nudge, message delete, retry, lag) and S2 (ask exclusions)."""
    cid, ch, other, mid = uid(), uid(), uid(), uid()
    for c in (ch, other):
        await store.put_settings(channel_id=c, community_id=cid, lens_enabled=True, cloud_for_private=False,
                                 consent_version="v1", actor=uid(), if_match=None)  # fmt: skip
    assert len(await store.channels_to_scan(10, 900)) == 2  # both claimed for 15 minutes
    assert await store.discovery_lag() == 0.0
    assert await store.nudge_scans([ch]) == 1
    assert await store.nudge_scans([ch]) == 0  # already due: idempotent
    assert [w[0] for w in await store.channels_to_scan(10, 900)] == [ch]
    assert await store.nudge_community_scans([cid]) == 2
    assert await store.discovery_lag() >= 0.0
    assert len(await store.channels_to_scan(10, 900)) == 2
    await store.retry_scans([other], 60)
    await store.retry_scans([other], 3600)  # LEAST: never pushes a retry later
    row = await store.pool.fetchval(
        "SELECT attachments_scan_at <= now() + interval '61 seconds' FROM lens.channel_settings WHERE channel_id = $1",
        other,
    )
    assert row is True

    await store.add_attachment_source(channel_id=ch, community_id=cid, asset_id=uid(), title="a.pdf",
                                      sensitivity="PRIVATE", message_id=mid)  # fmt: skip
    await store.add_attachment_source(channel_id=ch, community_id=cid, asset_id=uid(), title="b.pdf",
                                      sensitivity="PRIVATE")  # fmt: skip
    assert await store.recheck_channel_attachments([ch]) == 2
    assert await store.remove_message_sources([mid]) == 1
    assert await store.remove_message_sources([mid]) == 0  # redelivered event
    gh = await store.add_github_source(channel_id=ch, community_id=cid, installation_id=1, account_login="acme",
                                       repo_id=7, repo_full_name="acme/secret", repo_private=True, branch="main",
                                       path_globs=[], sensitivity="PRIVATE", granted_by=uid())  # fmt: skip
    assert gh is not None
    exclusions = dict(await store.ask_exclusions(ch))
    assert len(exclusions) == 2
    assert exclusions[gh.id] is False  # private repo: skipped only in a guest-visible channel
    assert sorted(exclusions.values()) == [False, True]
    assert await store.ask_exclusions(other) == []
