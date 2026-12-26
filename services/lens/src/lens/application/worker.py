"""Background roles of lens-worker (plan §4, B2):

- discovery: new attachments of Lens-enabled channels → sources + PARSE jobs;
- parse: download a CLEAN file, parse it in a child process, store chunks;
- recheck: hourly, an attachment that was deleted or hidden is purged;
- purge (Q3): REMOVING sources are deleted and Search is told;
- outbox: relay `lens.*` to SNS (LocalStack).

Logs carry bounded codes only: never file names, text, URLs or keys.
"""

from __future__ import annotations

import asyncio
import hashlib
import json
import logging
import time
from datetime import UTC, datetime
from typing import Any, Protocol

from glitch_ai.clients.http import NotFound, Unavailable
from glitch_ai.guard.budget import WorkloadBudget, WorkloadBudgetExceeded
from lens.adapters.outbound.clients import MessagingFiles, ScanPending
from lens.adapters.postgres.store import Job, Store
from lens.application.isolation import run_parse
from lens.application.parsing import detect_format
from lens.application.service import Authz, Visibility
from lens.domain.model import MAX_FILE_BYTES, MAX_PDF_PAGES, Parsed, ParseRejected, chunk, sensitivity_for_attachment
from lens.metrics import metrics

log = logging.getLogger("lens")

DISCOVERY_EVERY_S = 60  # without the event consumer; with it, LENS_DISCOVERY_RECONCILE_S
SCAN_BATCH = 40
SCAN_CONCURRENCY = 4
RETRY_SCAN_S = 60
SCAN_STATES = ("CLEAN", "PENDING")  # PENDING files are parsed once Messaging marks them CLEAN
MAX_ATTEMPTS = 5
# Rejections that will not change on retry, and those that wait for a budget period.
BUDGET_CODES = frozenset({"ocr_budget"})


class Events(Protocol):
    enabled: bool

    async def publish(
        self,
        *,
        event_id: str,
        event_type: str,
        community_id: str,
        channel_id: str,
        occurred_at: datetime,
        payload: dict[str, Any],
        traceparent: str | None,
    ) -> None: ...


def _format(content_type: str, filename: str) -> str:
    try:
        return detect_format(content_type, filename)
    except ParseRejected:
        return "other"


class Discovery:
    """Scans Lens channels for new attachments (S1).

    With the event consumer on, a channel is scanned when a message with
    attachments arrives (nudge) and otherwise only every `every_s` as a
    reconciliation. One pass groups the due channels by community: one
    directory read per community, one guest-visibility call per community,
    and at most `concurrency` scans at a time.
    """

    def __init__(
        self,
        *,
        store: Store,
        community: Authz,
        visibility: Visibility,
        files: MessagingFiles,
        every_s: int = DISCOVERY_EVERY_S,
        concurrency: int = SCAN_CONCURRENCY,
    ) -> None:
        self.store, self.community, self.visibility, self.files = store, community, visibility, files
        self.every_s, self.concurrency = every_s, concurrency

    async def run_once(self, limit: int = SCAN_BATCH) -> int:
        work = await self.store.channels_to_scan(limit, self.every_s)
        if work:
            by_community: dict[str, list[tuple[str, int]]] = {}
            for channel_id, community_id, after_seq in work:
                by_community.setdefault(community_id, []).append((channel_id, after_seq))
            sem = asyncio.Semaphore(self.concurrency)
            await asyncio.gather(*(self._community(c, chans, sem) for c, chans in by_community.items()))
        metrics.discovery_lag.set(await self.store.discovery_lag())
        metrics.worker_last.labels("discovery").set(time.time())
        return len(work)

    async def _failed(self, outcome: str, channel_ids: list[str]) -> None:
        metrics.discovery.labels(outcome).inc(len(channel_ids))
        if outcome == "unavailable":
            metrics.dependency_errors.labels("messaging_or_community").inc()
        # Retry soon instead of at the next reconciliation (a nudge is not repeated).
        await self.store.retry_scans(channel_ids, RETRY_SCAN_S)

    async def _community(self, community_id: str, chans: list[tuple[str, int]], sem: asyncio.Semaphore) -> None:
        ids = [c for c, _ in chans]
        try:
            async with sem:
                directory = await self.community.list_channels(community_id)
                if not directory.ai_enabled:
                    await self.store.disable_community(community_id, "AI_DISABLED")
                    metrics.discovery.labels("ok").inc(len(chans))
                    return
                live = {c for c, _ in directory.channels}
                keep: list[tuple[str, int]] = []
                for channel_id, after_seq in chans:
                    if channel_id not in live or channel_id in directory.ai_disabled_channel_ids:
                        await self.store.disable_channel(channel_id, "AI_DISABLED")
                        metrics.discovery.labels("ok").inc()
                    else:
                        keep.append((channel_id, after_seq))
                guests = await self.visibility.guest_visible([(c, community_id) for c, _ in keep]) if keep else set()
        except Unavailable:
            await self._failed("unavailable", ids)
            return
        except Exception:
            log.warning("discovery failed", exc_info=True)
            await self._failed("error", ids)
            return

        async def one(channel_id: str, after_seq: int) -> None:
            async with sem:
                try:
                    await self._scan(channel_id, community_id, after_seq, channel_id in guests)
                    metrics.discovery.labels("ok").inc()
                except Unavailable:
                    await self._failed("unavailable", [channel_id])
                except Exception:
                    log.warning("discovery failed", exc_info=True)
                    await self._failed("error", [channel_id])

        await asyncio.gather(*(one(c, seq) for c, seq in keep))

    async def _scan(self, channel_id: str, community_id: str, after_seq: int, guest: bool) -> None:
        sensitivity = sensitivity_for_attachment(guest)
        page = await self.files.attachments(channel_id, after_seq)
        for a in page.items:
            if (
                a.scan_state not in SCAN_STATES
                or a.size > MAX_FILE_BYTES
                or _format(a.content_type, a.filename) == "other"
            ):
                continue
            await self.store.add_attachment_source(
                channel_id=channel_id,
                community_id=community_id,
                asset_id=a.asset_id,
                title=a.filename or "attachment",
                sensitivity=sensitivity,
                message_id=a.message_id or None,
            )
        if page.next_after_seq is not None:
            await self.store.advance_scan(channel_id, page.next_after_seq, more=True)
        elif page.items:
            await self.store.advance_scan(channel_id, max(a.seq for a in page.items), more=False)


class Parser:
    def __init__(
        self,
        *,
        store: Store,
        files: MessagingFiles,
        parse_budget: WorkloadBudget,
        ocr_budget: WorkloadBudget,
        timeout_s: float,
        parse_fn: Any = run_parse,
    ) -> None:
        self.store, self.files = store, files
        self.parse_budget, self.ocr_budget = parse_budget, ocr_budget
        self.timeout_s = timeout_s
        self._parse = parse_fn

    async def run_once(self, limit: int = 2) -> int:
        jobs = await self.store.lease_jobs("PARSE", limit, self.timeout_s + 120)
        for job in jobs:
            try:
                await self._one(job)
            except Exception as e:
                code = f"error:{type(e).__name__}"[:60]
                log.warning("parse job failed", extra={"error": code})
                if job.attempts >= MAX_ATTEMPTS:
                    await self.store.finish_job(job.id, "FAILED", code)
                    await self.store.set_source_state(job.source_id, "ERROR", "unavailable")
                else:
                    await self.store.defer_job(job.id, 30.0 * job.attempts, code)
        metrics.worker_last.labels("parse").set(time.time())
        return len(jobs)

    async def _ocr_left(self, community_id: str) -> int:
        cap = self.ocr_budget.limit.cap
        if cap == 0:
            return MAX_PDF_PAGES
        return max(0, cap - await self.ocr_budget.used(community_id))

    async def _one(self, job: Job) -> None:
        src = await self.store.get_source(job.source_id)
        if src is None or src.state == "REMOVING":
            await self.store.finish_job(job.id, "DONE")
            return
        asset_id = str(job.payload.get("asset_id") or src.ref)
        try:
            reservation = await self.parse_budget.reserve(job.community_id, 1)
        except WorkloadBudgetExceeded as e:
            metrics.budget_refusals.labels("lens.parse").inc()
            await self.store.set_source_state(src.id, "DEFERRED", "budget_exceeded")
            await self.store.defer_job(job.id, float(e.retry_after_s), "budget_exceeded")
            return
        fmt = "other"
        started = time.monotonic()
        try:
            try:
                d = await self.files.download_url(src.channel_id, asset_id)
            except NotFound:
                await self.parse_budget.release(reservation)
                await self.store.remove_source(src.id, "ASSET_DELETED")
                await self.store.finish_job(job.id, "DONE")
                return
            except ScanPending:
                await self.parse_budget.release(reservation)
                await self.store.defer_job(job.id, 120.0, "scan_pending")
                return
            fmt = _format(d.content_type, d.filename)
            data = await self.files.fetch(d)
            ocr_left = await self._ocr_left(job.community_id)
            parsed: Parsed = await asyncio.to_thread(
                self._parse, data, d.content_type, d.filename, ocr_budget=ocr_left, timeout_s=self.timeout_s
            )
        except ParseRejected as e:
            metrics.parse.labels(fmt, e.code.split(":")[0]).inc()
            if e.code in BUDGET_CODES:
                await self.parse_budget.release(reservation)
                metrics.budget_refusals.labels("lens.ocr").inc()
                await self.store.set_source_state(src.id, "DEFERRED", "budget_exceeded")
                await self.store.defer_job(job.id, float(self.ocr_budget.seconds_to_reset()), "budget_exceeded")
                return
            await self.parse_budget.commit(reservation, 1)
            await self.store.set_source_state(src.id, "ERROR", e.code.split(":")[0])
            await self.store.finish_job(job.id, "FAILED", e.code)
            return
        except BaseException:
            await self.parse_budget.release(reservation)
            raise
        await self.parse_budget.commit(reservation, 1)
        if parsed.ocr_units:
            metrics.ocr_pages.labels("ok").inc(parsed.ocr_units)
            try:  # the parse was already limited to what was left
                r = await self.ocr_budget.reserve(job.community_id, parsed.ocr_units)
                await self.ocr_budget.commit(r, parsed.ocr_units)
            except WorkloadBudgetExceeded:
                metrics.budget_refusals.labels("lens.ocr").inc()
        chunks = chunk(parsed.segments)
        if not chunks:
            metrics.parse.labels(fmt, "no_text").inc()
            await self.store.set_source_state(src.id, "ERROR", "no_text")
            await self.store.finish_job(job.id, "DONE", "no_text")
            return
        await self.store.save_artifact(
            source_id=src.id,
            path="",
            content_sha256=hashlib.sha256(data).digest(),
            parser=parsed.parser,
            title=d.filename or src.title,
            commit_sha=None,
            chunks=chunks,
        )
        await self.store.finish_job(job.id, "DONE")
        metrics.parse.labels(fmt, "ok").inc()
        metrics.parse_seconds.labels(fmt).observe(time.monotonic() - started)


class Recheck:
    """An attachment whose message was deleted or hidden, or whose file was
    quarantined, answers 404 at Messaging: its source is purged. Presigning
    costs nothing at S3; no object is read here."""

    def __init__(self, *, store: Store, files: MessagingFiles) -> None:
        self.store, self.files = store, files

    async def run_once(self, limit: int = 20) -> int:
        due = await self.store.due_attachment_checks(limit)
        for source_id, channel_id, asset_id in due:
            try:
                await self.files.download_url(channel_id, asset_id)
            except NotFound:
                await self.store.remove_source(source_id, "ASSET_DELETED")
            except (ScanPending, Unavailable):
                continue
        metrics.worker_last.labels("recheck").set(time.time())
        return len(due)


class Purger:
    def __init__(self, *, store: Store) -> None:
        self.store = store

    async def run_once(self) -> int:
        ages = await self.store.purge_batch()
        for age in ages:
            metrics.purge_seconds.observe(age)
        metrics.purge_oldest_age.set(await self.store.oldest_removing_age())
        metrics.worker_last.labels("purge").set(time.time())
        return len(ages)


class OutboxRelay:
    def __init__(self, *, store: Store, events: Events) -> None:
        self.store, self.events = store, events

    async def run_once(self) -> int:
        if not self.events.enabled:
            return 0
        rows = await self.store.outbox_batch()
        for r in rows:
            try:
                payload = r["payload"]
                if isinstance(payload, str):
                    payload = json.loads(payload)
                await self.events.publish(
                    event_id=str(r["id"]),
                    event_type=r["event_type"],
                    community_id=str(r["community_id"]),
                    channel_id=str(r["channel_id"]),
                    occurred_at=r["created_at"].astimezone(UTC),
                    payload=payload,
                    traceparent=r["traceparent"],
                )
            except Exception as e:
                metrics.outbox.labels("retry").inc()
                log.warning("outbox publish failed", extra={"event_type": r["event_type"], "error": type(e).__name__})
                await self.store.outbox_retry(r["id"], 10.0)
                continue
            await self.store.outbox_done(r["id"])
            metrics.outbox.labels("published").inc()
        metrics.outbox_pending.set(await self.store.outbox_pending())
        return len(rows)
