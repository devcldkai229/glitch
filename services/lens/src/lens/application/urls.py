"""Public URLs (C3, plan §4.4, contracts/lens-api.md #8).

- add: a manager of a Lens-enabled channel adds an https URL with consent;
  the host must resolve to public addresses only (SSRF guard), ≤ 20 per channel.
- fetch (parse role, no GitHub key): every 24 h with ETag / Last-Modified;
  the page is parsed in the killable child process like an attachment.
  A page that is gone, forbidden or disallowed by robots.txt stops serving
  (state ERROR) until it comes back.
"""

from __future__ import annotations

import asyncio
import hashlib
import logging
import time
from typing import Any, Protocol
from urllib.parse import urlsplit

from glitch_ai.guard.budget import WorkloadBudget, WorkloadBudgetExceeded
from lens.adapters.outbound.web import FetchFailed, Page, UrlRejected
from lens.adapters.postgres.store import Source, Store
from lens.application.isolation import run_parse
from lens.application.service import AlreadyBound, BindingLimit, ConsentRequired, LensService
from lens.domain.model import Parsed, ParseRejected, chunk
from lens.metrics import metrics

log = logging.getLogger("lens")

MAX_URLS_PER_CHANNEL = 20
URL_EVERY_S = 24 * 3600


class Fetcher(Protocol):
    async def check(self, url: str) -> str: ...

    async def fetch(self, url: str, *, etag: str | None = None, last_modified: str | None = None) -> Page | None: ...


def _title(url: str) -> str:
    p = urlsplit(url)
    return f"{p.hostname}{p.path if p.path != '/' else ''}"[:200]


class UrlBindings:
    def __init__(self, *, service: LensService, fetcher: Fetcher) -> None:
        self.service, self.fetcher = service, fetcher

    async def add(self, user_id: str, channel_id: str, *, url: str, consent: bool) -> Source:
        if not consent:
            raise ConsentRequired()
        community_id = await self.service.manageable_lens(user_id, channel_id)
        try:
            normalized = await self.fetcher.check(url)  # UrlRejected → 422
        except UrlRejected as e:
            # One code for "does not resolve" and "resolves inside": the answer
            # must not tell a manager which internal host names exist.
            if e.code in ("dns_failed", "blocked_address"):
                raise UrlRejected("unreachable") from e
            raise
        counts = await self.service.store.source_counts(channel_id)
        if counts.get("URL", 0) >= MAX_URLS_PER_CHANNEL:
            raise BindingLimit()
        src = await self.service.store.add_url_source(
            channel_id=channel_id,
            community_id=community_id,
            url=normalized,
            title=_title(normalized),
            granted_by=user_id,
        )
        if src is None:
            raise AlreadyBound()
        return src


class UrlFetch:
    def __init__(
        self,
        *,
        store: Store,
        fetcher: Fetcher,
        parse_budget: WorkloadBudget,
        timeout_s: float,
        parse_fn: Any = run_parse,
    ) -> None:
        self.store, self.fetcher, self.budget, self.timeout_s = store, fetcher, parse_budget, timeout_s
        self._parse = parse_fn

    async def run_once(self, limit: int = 4) -> int:
        due = await self.store.due_url_sources(limit, URL_EVERY_S)
        for source_id, community_id, url, etag, last_modified in due:
            outcome = "error"
            try:
                outcome = await self._one(source_id, community_id, url, etag, last_modified)
            except WorkloadBudgetExceeded as e:
                outcome = "budget"
                metrics.budget_refusals.labels("lens.parse").inc()
                await self.store.defer_source(source_id, float(e.retry_after_s), "budget_exceeded")
            except UrlRejected as e:
                outcome = "rejected"
                await self.store.set_source_state(source_id, "ERROR", f"url_{e.code}"[:40])
            except FetchFailed:
                outcome = "unavailable"
                await self.store.defer_source(source_id, 3600.0, "url_unavailable")
            except Exception as e:
                log.warning("url fetch failed", extra={"error": type(e).__name__})
                await self.store.defer_source(source_id, 3600.0, "sync_error")
            metrics.sync.labels("URL", outcome).inc()
        metrics.worker_last.labels("url").set(time.time())
        return len(due)

    async def _one(
        self, source_id: str, community_id: str, url: str, etag: str | None, last_modified: str | None
    ) -> str:
        reservation = await self.budget.reserve(community_id, 1)
        try:
            page = await self.fetcher.fetch(url, etag=etag, last_modified=last_modified)
            if page is None:
                await self.budget.release(reservation)
                await self.store.mark_synced(source_id, last_modified or "", etag)
                return "unchanged"
            name = urlsplit(page.url).path.rsplit("/", 1)[-1] or "index.html"
            parsed: Parsed = await asyncio.to_thread(
                self._parse, page.data, page.content_type, name, ocr_budget=0, timeout_s=self.timeout_s
            )
        except ParseRejected as e:
            await self.budget.commit(reservation, 1)
            await self.store.set_source_state(source_id, "ERROR", e.code.split(":")[0][:40])
            return "parse_rejected"
        except BaseException:
            await self.budget.release(reservation)
            raise
        await self.budget.commit(reservation, 1)
        chunks = chunk(parsed.segments)
        if not chunks:
            await self.store.set_source_state(source_id, "ERROR", "no_text")
            return "no_text"
        saved = await self.store.save_artifact(
            source_id=source_id,
            path="",
            content_sha256=hashlib.sha256(page.data).digest(),
            parser=parsed.parser,
            title=_title(page.url),
            commit_sha=None,
            chunks=chunks,
        )
        if saved is None:
            return "removed"
        await self.store.mark_synced(source_id, page.last_modified or "", page.etag)
        return "synced"
