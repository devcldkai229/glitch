"""Full backfill (DRIFT-24): every community's old messages into the search index.

Three steps, each resumable because progress is kept per channel:
1. plan      Community lists the communities, then their channels.
2. lexical   `workers` tasks claim channels and copy messages from Messaging
             into Elasticsearch and the ledger, page by page.
3. semantic  channels of communities with AI consent are handed to the chunker
             a few at a time, so new messages never wait behind the history.

Safe next to the live indexer: writes carry the content revision as external
version, tombstones win, and search re-reads every hit from Messaging before
showing it. Direct messages are never read (they belong to no community).
The run stops by itself when the disk gets low or a dependency stays down.
"""

from __future__ import annotations

import asyncio
import logging
import shutil
import time
from collections.abc import Callable, Sequence
from dataclasses import dataclass, field
from typing import Protocol

from glitch_ai.clients.community import MAX_COMMUNITY_PAGE, ChannelDirectory
from glitch_ai.clients.errors import ClientError, NotFound
from glitch_ai.clients.messaging import MessageReader, MessageRow
from search.adapters.es.index import EsIndex
from search.adapters.postgres.backfill import BackfillClaim, BackfillStore
from search.adapters.postgres.store import LedgerWrite
from search.application.chunker import message_projection

log = logging.getLogger("search.backfill")

PAGE = 500
CLAIM = 8
PLAN_PARALLEL = 32
MAX_ERRORS = 5  # in a row, per worker: a dependency is down; stop and resume later
_GONE = ("DELETING", "DELETED")


class Directory(Protocol):
    async def list_communities(self, after_id: str = "", limit: int = MAX_COMMUNITY_PAGE) -> list[str]: ...

    async def list_channels(self, community_id: str) -> ChannelDirectory: ...


class DiskLow(Exception):
    """Less free space than the caller allowed."""


@dataclass
class Progress:
    messages: int = 0
    channels: int = 0
    started: float = field(default_factory=time.monotonic)

    @property
    def rate(self) -> float:
        return self.messages / max(0.001, time.monotonic() - self.started)


class Backfill:
    def __init__(
        self,
        *,
        store: BackfillStore,
        index: EsIndex,
        messages: MessageReader,
        community: Directory,
        workers: int = 8,
        free_bytes: Callable[[], int] | None = None,
        min_free_bytes: int = 0,
        backoff_s: float = 1.0,
    ) -> None:
        self.store = store
        self.index = index
        self.messages = messages
        self.community = community
        self.workers = workers
        self.free_bytes = free_bytes
        self.min_free_bytes = min_free_bytes
        self.backoff_s = backoff_s
        self.progress = Progress()
        self.stop = asyncio.Event()

    # ---- 1. plan -----------------------------------------------------------
    async def plan(self, *, restart: bool = False) -> int:
        """Adds channels not planned yet. `restart` visits every community again
        (new channels, changed AI consent); channels keep their progress."""
        after = "" if restart else await self.store.last_planned()
        planned = 0
        while not self.stop.is_set():
            ids = await self.community.list_communities(after, MAX_COMMUNITY_PAGE)
            for i in range(0, len(ids), PLAN_PARALLEL):
                found = await asyncio.gather(*(self._channels(c) for c in ids[i : i + PLAN_PARALLEL]))
                rows = [r for channels in found for r in channels]
                await self.store.plan(rows)
                planned += len(rows)
            if len(ids) < MAX_COMMUNITY_PAGE:
                break
            after = ids[-1]
        return planned

    async def _channels(self, community_id: str) -> list[tuple[str, str, bool]]:
        try:
            d = await self.community.list_channels(community_id)
        except NotFound:
            return []
        if d.community_state in _GONE:
            return []
        return [
            (cid, community_id, d.ai_enabled and cid not in d.ai_disabled_channel_ids)
            for cid, state in d.channels
            if state != "DELETED"
        ]

    # ---- 2. lexical --------------------------------------------------------
    async def lexical(self) -> Progress:
        """Raises DiskLow or the dependency's error after every worker has stopped."""
        self.progress = Progress()
        results = await asyncio.gather(*(self._worker() for _ in range(self.workers)), return_exceptions=True)
        for r in results:
            if isinstance(r, BaseException):
                raise r
        return self.progress

    async def _worker(self) -> None:
        errors = 0
        while not self.stop.is_set():
            claims = await self.store.claim(CLAIM)
            if not claims:
                return
            for n, claim in enumerate(claims):
                if self.stop.is_set():
                    await self._release(claims[n:])
                    return
                try:
                    self._check_disk()
                    await self._channel(claim)
                    errors = 0
                except DiskLow:
                    self.stop.set()
                    await self._release(claims[n:])
                    raise
                except (ClientError, RuntimeError) as e:
                    errors += 1
                    log.warning(
                        "backfill channel failed", extra={"channel_id": claim.channel_id, "error": type(e).__name__}
                    )
                    if errors >= MAX_ERRORS:
                        self.stop.set()
                        await self._release(claims[n:])
                        raise
                    await self._release([claim])
                    await asyncio.sleep(self.backoff_s * 2**errors)

    async def _release(self, claims: Sequence[BackfillClaim]) -> None:
        await self.store.release([c.channel_id for c in claims])

    def _check_disk(self) -> None:
        if self.free_bytes is not None and self.free_bytes() < self.min_free_bytes:
            raise DiskLow(f"less than {self.min_free_bytes // 2**30} GB free")

    async def _channel(self, claim: BackfillClaim) -> None:
        after = claim.next_seq
        while True:
            page = await self.messages.range(claim.channel_id, after, limit=PAGE)
            writes = await self._write(claim.community_id, page.items)
            done = page.next_after_seq is None
            after = page.next_after_seq or max((r.seq for r in page.items), default=after)
            await self.store.advance(claim.channel_id, after, writes, done=done)
            self.progress.messages += len(writes)
            if done:
                self.progress.channels += 1
                return
            if self.stop.is_set():
                await self._release([claim])
                return

    async def _write(self, community_id: str, rows: Sequence[MessageRow]) -> list[LedgerWrite]:
        visible = [r for r in rows if r.visible]
        # An erased author's documents are removed for good, version included, so
        # the ledger is what keeps a page read before the erasure out.
        gone = await self.store.tombstoned([r.id for r in visible])
        ops, writes = message_projection(community_id, [r for r in visible if r.id not in gone])
        if ops and not all(await self.index.bulk(ops)):
            raise RuntimeError("bulk partially failed")
        return writes

    # ---- 3. semantic -------------------------------------------------------
    async def feed(self, queue_target: int = 64, poll_s: float = 5.0, debounce_s: int = 0) -> int:
        """Hands channels to the running chunker until none is left."""
        total = 0
        while not self.stop.is_set():
            total += await self.store.feed_semantic(queue_target, debounce_s)
            if (await self.store.status()).semantic_todo == 0:
                break
            self._check_disk()
            await asyncio.sleep(poll_s)
        return total


def free_bytes_of(path: str, every_s: float = 5.0) -> Callable[[], int]:
    """Free space of a path, measured at most once per `every_s`."""
    at = float("-inf")
    free = 0

    def read() -> int:
        nonlocal at, free
        now = time.monotonic()
        if now - at > every_s:
            at, free = now, shutil.disk_usage(path).free
        return free

    return read
