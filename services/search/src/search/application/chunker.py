"""Chunker worker (search §3.2): dirty channels → conversation windows → vectors.

Every poll: claim due channels (debounced 2 min, lease, SKIP LOCKED) → read
Messaging range from the first affected window → build windows → embed only
new or changed windows (content hash) → upsert ES + ledger → drop stale.
Channels of communities without AI consent (or opted out) get no vectors; a
`lexical` mark (backfill) also re-indexes the message projection.
Work per claim is bounded (MAX_MESSAGES_PER_RUN); the rest continues next pass.
"""

from __future__ import annotations

import asyncio
import contextlib
import logging
from collections.abc import Sequence
from dataclasses import dataclass
from typing import Any

from opentelemetry.trace import SpanKind

from glitch_ai.clients.community import ChannelDirectory, CommunityAuthz
from glitch_ai.clients.errors import ClientError, NotFound
from glitch_ai.clients.messaging import MessageReader, MessageRow
from glitch_ai.providers.errors import ProviderError
from glitch_ai.providers.registry import ResilientEmbedding
from glitch_ai.tracing import tracer
from search import metrics
from search.adapters.es.index import ChunkDoc, EsIndex, MessageDoc
from search.adapters.postgres.store import DirtyClaim, DirtyMark, LedgerWrite, SearchStore, iso
from search.application.hydrate import to_line
from search.domain.chunking import build_windows, plan_rebuild

log = logging.getLogger("search.chunker")

MAX_MESSAGES_PER_RUN = 2000
PAGE = 500
CLAIM_BATCH = 8
PARALLEL = 3  # channels at once: one reads or writes while another waits for the model
MAX_ATTEMPTS_BACKOFF_S = 600
BACKFILL_EVENT_ID = "00000000-0000-7000-8000-000000000000"


@dataclass(frozen=True)
class ChunkStats:
    channels: int = 0
    embedded: int = 0
    kept: int = 0
    deleted: int = 0
    lexical: int = 0


class Chunker:
    def __init__(
        self,
        *,
        store: SearchStore,
        index: EsIndex,
        messages: MessageReader,
        community: CommunityAuthz,
        embedder: ResilientEmbedding | None,
        index_name: str,
        debounce_s: int,
    ) -> None:
        self.store = store
        self.index = index
        self.messages = messages
        self.community = community
        self.embedder = embedder
        self.index_name = index_name
        self.debounce_s = debounce_s
        self._dirs: dict[str, ChannelDirectory] = {}

    async def run_forever(self, poll_s: float, stop: asyncio.Event) -> None:
        while not stop.is_set():
            try:
                stats = await self.run_once()
                if stats.channels:
                    log.info("chunk pass", extra=stats.__dict__)
                # A full claim means more is waiting: go on at once instead of
                # sleeping. A failed channel carries its own backoff, so this cannot spin.
                if stats.channels >= CLAIM_BATCH:
                    await asyncio.sleep(0)
                    continue
            except Exception:
                log.exception("chunk pass failed")
            with contextlib.suppress(TimeoutError):
                await asyncio.wait_for(stop.wait(), timeout=poll_s)

    async def run_once(self, *, debounce_s: int | None = None) -> ChunkStats:
        claims = await self.store.claim_dirty(
            limit=CLAIM_BATCH, debounce_s=self.debounce_s if debounce_s is None else debounce_s
        )
        self._dirs.clear()
        gate = asyncio.Semaphore(PARALLEL)

        async def one(claim: DirtyClaim) -> ChunkStats:
            async with gate:
                return await self._claimed(claim)

        done = await asyncio.gather(*(one(c) for c in claims))
        return ChunkStats(
            channels=len(claims),
            embedded=sum(s.embedded for s in done),
            kept=sum(s.kept for s in done),
            deleted=sum(s.deleted for s in done),
            lexical=sum(s.lexical for s in done),
        )

    async def _claimed(self, claim: DirtyClaim) -> ChunkStats:
        try:
            # One trace per channel pass; idle polls make no trace (orphan DB spans are not sampled).
            with tracer().start_as_current_span(
                "chunker channel",
                kind=SpanKind.CONSUMER,  # consumes the dirty-channel queue: a trace may start here
                attributes={"glitch.channel_id": str(claim.channel_id)},
            ):
                stats = await self._process(claim)
        except (ClientError, ProviderError, RuntimeError):
            backoff = min(MAX_ATTEMPTS_BACKOFF_S, 30 * (2 ** min(claim.attempts, 5)))
            log.warning(
                "chunk claim failed; will retry",
                extra={"channel_id": claim.channel_id, "attempts": claim.attempts, "backoff_s": backoff},
                exc_info=True,
            )
            await self.store.release_dirty(claim, backoff_s=backoff)
            metrics.chunk_claims.labels(outcome="retry").inc()
            return ChunkStats()
        metrics.chunk_claims.labels(outcome="ok").inc()
        return stats

    async def _directory(self, community_id: str) -> ChannelDirectory | None:
        if community_id not in self._dirs:
            try:
                self._dirs[community_id] = await self.community.list_channels(community_id)
            except NotFound:
                return None
        return self._dirs[community_id]

    async def _read(self, channel_id: str, after_seq: int) -> tuple[list[MessageRow], int | None]:
        rows: list[MessageRow] = []
        cursor: int | None = after_seq
        while cursor is not None and len(rows) < MAX_MESSAGES_PER_RUN:
            page = await self.messages.range(channel_id, cursor, limit=PAGE)
            rows.extend(page.items)
            cursor = page.next_after_seq
        return rows, cursor

    async def _process(self, claim: DirtyClaim) -> ChunkStats:
        directory = await self._directory(claim.community_id)
        if directory is None or directory.community_state in ("DELETING", "DELETED"):
            await self.store.drop_dirty(claim)
            return ChunkStats()
        semantic = (
            directory.ai_enabled
            and self.embedder is not None
            and claim.channel_id not in directory.ai_disabled_channel_ids
        )
        if not semantic and not claim.lexical:
            await self.store.drop_dirty(claim)
            return ChunkStats()

        start = claim.min_seq
        existing = []
        if semantic:
            # Widen to the first window touching the change, then take every
            # window from there on (other threads' windows included), so an
            # unchanged window is recognised by its hash instead of re-embedded.
            touching = await self.store.chunks_from(self.index_name, claim.channel_id, claim.min_seq)
            start = min([claim.min_seq, *(e.seq_from for e in touching)])
            existing = await self.store.chunks_from(self.index_name, claim.channel_id, start)
            start = min([start, *(e.seq_from for e in existing)])
        rows, more = await self._read(claim.channel_id, max(0, start - 1))

        lexical = await self._reindex_lexical(claim, rows) if claim.lexical else 0
        if not semantic:
            await self._done(claim, more)
            return ChunkStats(lexical=lexical)

        visible = [r for r in rows if r.visible]
        windows = build_windows(self.index_name, claim.channel_id, [to_line(r) for r in visible])
        if more is not None and windows:
            # The last window may continue past this page: rebuild it next run.
            last = max(windows, key=lambda w: w.seq_to)
            windows = [w for w in windows if w is not last]
            more = last.seq_from - 1
        plan = plan_rebuild(windows, existing)
        authors = {r.id: r.author_id for r in visible}
        if plan.upsert and self.embedder is not None:
            vectors = await self.embedder.embed([c.text for c in plan.upsert], "document")
            docs = [
                ChunkDoc(
                    chunk_id=c.chunk_id,
                    community_id=claim.community_id,
                    channel_id=c.channel_id,
                    thread_root_id=c.thread_root_id,
                    seq_from=c.seq_from,
                    seq_to=c.seq_to,
                    message_ids=c.message_ids,
                    anchor_message_id=c.anchor_message_id,
                    author_ids=sorted({a for m in c.message_ids if (a := authors.get(m))}),
                    time_from=iso(c.time_from),
                    time_to=iso(c.time_to),
                    text=c.text,
                    embedding=v,
                )
                for c, v in zip(plan.upsert, vectors, strict=True)
            ]
            await self.index.upsert_chunks(docs)
        # Stale windows that fall inside the range we re-read.
        stale = [d for d in plan.delete if more is None or self._before(d, existing, more)]
        await self.index.delete_chunks(claim.community_id, stale)
        await self.store.save_chunks(self.index_name, claim.community_id, plan.upsert, stale)
        await self._done(claim, more)
        return ChunkStats(embedded=len(plan.upsert), kept=len(plan.keep), deleted=len(stale), lexical=lexical)

    @staticmethod
    def _before(chunk_id: str, existing: Sequence[object], limit: int) -> bool:
        for e in existing:
            if getattr(e, "chunk_id", None) == chunk_id:
                return int(getattr(e, "seq_from", 0)) <= limit
        return True

    async def _done(self, claim: DirtyClaim, more: int | None) -> None:
        if more is None:
            await self.store.finish_dirty(claim)
        else:
            await self.store.continue_dirty(claim, more + 1, self.debounce_s)

    async def _reindex_lexical(self, claim: DirtyClaim, rows: Sequence[MessageRow]) -> int:
        """Backfill: write the message projection from Messaging (external versions keep it idempotent)."""
        ops, writes = message_projection(claim.community_id, [r for r in rows if r.visible])
        if not ops:
            return 0
        if not all(await self.index.bulk(ops)):
            raise RuntimeError("lexical backfill bulk partially failed")
        await self.store.apply(writes, [], [])
        return len(writes)


def message_projection(community_id: str, rows: Sequence[MessageRow]) -> tuple[list[dict[str, Any]], list[LedgerWrite]]:
    """Bulk operations and ledger rows for visible messages read back from Messaging."""
    ops: list[dict[str, Any]] = []
    writes: list[LedgerWrite] = []
    for r in rows:
        ops.extend(
            EsIndex.index_message_ops(
                MessageDoc(
                    message_id=r.id,
                    community_id=community_id,
                    channel_id=r.channel_id,
                    seq=r.seq,
                    author_id=r.author_id,
                    body=r.body or "",
                    created_at=r.created_at,
                    content_revision=r.content_revision,
                    thread_root_id=r.thread_root_id,
                    kind=r.kind,
                    has_attachment=r.has_attachment,
                )
            )
        )
        writes.append(
            LedgerWrite(
                r.id, community_id, r.channel_id, r.author_id, r.seq, r.content_revision, "ACTIVE", BACKFILL_EVENT_ID
            )
        )
    return ops, writes


async def schedule_backfill(store: SearchStore, community: CommunityAuthz, community_id: str, *, lexical: bool) -> int:
    """Mark every live channel of a community dirty from seq 0."""
    directory = await community.list_channels(community_id)
    marks = [DirtyMark(cid, community_id, 0, lexical) for cid, state in directory.channels if state != "DELETED"]
    await store.mark_dirty(marks)
    return len(marks)
