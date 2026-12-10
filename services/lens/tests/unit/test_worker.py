"""Worker roles: discovery, parse, recheck (fakes only, no network)."""

from __future__ import annotations

from typing import Any

import fakeredis.aioredis
import pytest

from glitch_ai.guard.budget import WorkloadBudget, WorkloadLimit
from lens.adapters.outbound.clients import AttachmentPage, Unavailable
from lens.adapters.postgres.store import ChannelSettings, Job
from lens.application.parsing import parse
from lens.application.worker import RETRY_SCAN_S, Discovery, Parser, Recheck
from lens.domain.model import ParseRejected
from tests.unit.fakes import FakeCommunity, FakeFiles, FakeStore, FakeVisibility, attachment, uid


def _parse(data: bytes, ct: str, name: str, *, ocr_budget: int, timeout_s: float) -> Any:
    return parse(data, ct, name, ocr=None, ocr_budget=ocr_budget)


@pytest.fixture
def world() -> Any:
    cid, ch = uid(), uid()
    store = FakeStore()
    store.settings[ch] = ChannelSettings(ch, cid, True, False, "v", 1)
    return cid, ch, store


def budgets(parse_cap: int = 10, ocr_cap: int = 10) -> tuple[WorkloadBudget, WorkloadBudget]:
    r = fakeredis.aioredis.FakeRedis()
    return (
        WorkloadBudget(r, WorkloadLimit("lens.parse", parse_cap, "day")),
        WorkloadBudget(r, WorkloadLimit("lens.ocr", ocr_cap, "day")),
    )


async def test_discovery_adds_clean_and_pending_files_with_channel_sensitivity(world: Any) -> None:
    cid, ch, store = world
    files = FakeFiles()
    files.pages.append(
        AttachmentPage(
            [
                attachment("a1", 3),
                attachment("a2", 5, state="PENDING"),
                attachment("bad", 6, state="QUARANTINED"),
                attachment("zip", 7, name="x.zip", ct="application/zip"),
            ],
            None,
        )
    )
    d = Discovery(
        store=store, community=FakeCommunity(community_of={ch: cid}), visibility=FakeVisibility({ch}), files=files
    )  # type: ignore[arg-type]
    assert await d.run_once() == 1
    assets = sorted(x.asset for x in store.sources.values())
    assert assets == ["a1", "a2"]
    assert {x.s.sensitivity for x in store.sources.values()} == {"PUBLIC"}  # guest-visible channel
    assert store.scan[ch] == 7  # skipped files still move the cursor
    # Second pass: the same files are not added twice.
    files.pages.append(AttachmentPage([attachment("a1", 3)], None))
    await d.run_once()
    assert len(store.sources) == 2


async def test_discovery_in_a_private_channel_marks_files_private(world: Any) -> None:
    cid, ch, store = world
    files = FakeFiles()
    files.pages.append(AttachmentPage([attachment("a1", 1)], None))
    d = Discovery(
        store=store, community=FakeCommunity(community_of={ch: cid}), visibility=FakeVisibility(), files=files
    )  # type: ignore[arg-type]
    await d.run_once()
    assert next(iter(store.sources.values())).s.sensitivity == "PRIVATE"


async def test_discovery_purges_when_ai_is_turned_off(world: Any) -> None:
    cid, ch, store = world
    off = FakeCommunity(community_of={ch: cid}, ai_off_channels={ch})
    d = Discovery(store=store, community=off, visibility=FakeVisibility(), files=FakeFiles())  # type: ignore[arg-type]
    await d.run_once()
    assert store.channel_disabled == [(ch, "AI_DISABLED")]
    whole = FakeCommunity(community_of={ch: cid}, ai_enabled=False)
    store.channel_disabled.clear()
    await Discovery(store=store, community=whole, visibility=FakeVisibility(), files=FakeFiles()).run_once()  # type: ignore[arg-type]
    assert store.channel_disabled == [(cid, "AI_DISABLED")]


class _CountingCommunity(FakeCommunity):
    def __init__(self, **kw: Any) -> None:
        super().__init__(**kw)
        self.lists = 0

    async def list_channels(self, community_id: str) -> Any:
        self.lists += 1
        if self.down:
            raise Unavailable("community down")
        return await super().list_channels(community_id)


class _CountingVisibility(FakeVisibility):
    calls: int = 0

    async def guest_visible(self, pairs: Any) -> set[str]:
        self.calls += 1
        return await super().guest_visible(pairs)


async def test_discovery_reads_each_community_once_and_keeps_the_message_id(world: Any) -> None:
    """S1: one directory and one guest-visibility call per community, not per channel."""
    cid, ch, store = world
    ch2 = uid()
    store.settings[ch2] = ChannelSettings(ch2, cid, True, False, "v", 1)
    community = _CountingCommunity(community_of={ch: cid, ch2: cid})
    visibility = _CountingVisibility()
    files = FakeFiles()
    a = attachment("a1", 1)
    files.pages.append(AttachmentPage([a], None))
    d = Discovery(store=store, community=community, visibility=visibility, files=files)  # type: ignore[arg-type]
    assert await d.run_once() == 2
    assert (community.lists, visibility.calls) == (1, 1)
    [sid] = store.sources
    assert store.message_of[sid] == a.message_id


async def test_discovery_failure_retries_the_channels_soon(world: Any) -> None:
    cid, ch, store = world
    community = _CountingCommunity(community_of={ch: cid}, down=True)
    d = Discovery(store=store, community=community, visibility=FakeVisibility(), files=FakeFiles())  # type: ignore[arg-type]
    await d.run_once()
    assert store.retries == [(ch, RETRY_SCAN_S)]
    assert store.sources == {}


def _job(store: FakeStore, cid: str, ch: str, asset: str) -> Job:
    sid = store.add_source(ch, cid, state="PENDING", asset=asset)
    return Job(id=uid(), kind="PARSE", source_id=sid, community_id=cid, attempts=1, payload={"asset_id": asset})  # type: ignore[arg-type]


class _JobStore(FakeStore):
    def __init__(self) -> None:
        super().__init__()
        self.queue: list[Job] = []

    async def lease_jobs(self, kind: str, limit: int, lease_s: float) -> list[Job]:
        out, self.queue = self.queue[:limit], self.queue[limit:]
        return out


def _parser(store: FakeStore, files: FakeFiles, parse_cap: int = 10) -> Parser:
    p, o = budgets(parse_cap)
    return Parser(store=store, files=files, parse_budget=p, ocr_budget=o, timeout_s=10, parse_fn=_parse)  # type: ignore[arg-type]


async def test_parse_stores_chunks_and_activates_the_source() -> None:
    store, files = _JobStore(), FakeFiles()
    cid, ch = uid(), uid()
    files.objects["a1"] = (b"The webhook verifies the HMAC signature.", "text/plain", "notes.txt")
    job = _job(store, cid, ch, "a1")
    store.queue.append(job)
    assert await _parser(store, files).run_once() == 1
    assert len(store.artifacts) == 1
    assert store.artifacts[0]["chunks"][0].anchor == "L1-L1"
    assert store.sources[job.source_id].s.state == "ACTIVE"
    assert store.states[f"job:{job.id}"] == ("DONE", None)


async def test_parse_deleted_file_purges_the_source() -> None:
    store, files = _JobStore(), FakeFiles()
    job = _job(store, uid(), uid(), "gone")
    store.queue.append(job)
    await _parser(store, files).run_once()
    assert store.removed == [(job.source_id, "ASSET_DELETED")]
    assert files.fetches == 0


async def test_parse_waits_for_the_scan() -> None:
    store, files = _JobStore(), FakeFiles()
    files.pending.add("a1")
    job = _job(store, uid(), uid(), "a1")
    store.queue.append(job)
    await _parser(store, files).run_once()
    assert store.states[f"job:{job.id}"] == ("DEFERRED", "scan_pending")
    assert files.fetches == 0


async def test_parse_budget_is_a_hard_limit() -> None:
    store, files = _JobStore(), FakeFiles()
    cid, ch = uid(), uid()
    for a in ("a1", "a2"):
        files.objects[a] = (b"some text here", "text/plain", f"{a}.txt")
        store.queue.append(_job(store, cid, ch, a))
    parser = _parser(store, files, parse_cap=1)
    await parser.run_once()
    deferred = [k for k, v in store.states.items() if v == ("DEFERRED", "budget_exceeded")]
    assert len(store.artifacts) == 1
    assert len(deferred) == 2  # the job and its source
    assert files.fetches == 1  # the refused file was never downloaded


async def test_parse_rejection_marks_the_source_error_without_content() -> None:
    store, files = _JobStore(), FakeFiles()
    files.objects["a1"] = (b"%PDF-1.4 broken", "application/pdf", "x.pdf")
    job = _job(store, uid(), uid(), "a1")
    store.queue.append(job)
    await _parser(store, files).run_once()
    assert store.states[job.source_id] == ("ERROR", "corrupt_file")
    assert store.states[f"job:{job.id}"] == ("FAILED", "corrupt_file")


async def test_recheck_purges_files_that_disappeared() -> None:
    store, files = FakeStore(), FakeFiles()
    cid, ch = uid(), uid()
    alive = store.add_source(ch, cid, asset="alive")
    gone = store.add_source(ch, cid, asset="gone")
    files.objects["alive"] = (b"x", "text/plain", "a.txt")

    async def due(limit: int) -> list[tuple[str, str, str]]:
        return [(alive, ch, "alive"), (gone, ch, "gone")]

    store.due_attachment_checks = due  # type: ignore[method-assign]
    assert await Recheck(store=store, files=files).run_once() == 2  # type: ignore[arg-type]
    assert store.removed == [(gone, "ASSET_DELETED")]
    assert files.fetches == 0  # presign only, no object read


def test_parse_rejected_carries_a_code_only() -> None:
    e = ParseRejected("zip_bomb")
    assert str(e) == "zip_bomb"
