"""Background loops (AI-5 §3.2, §3.3): warm closed segments, schedule and
build daily digests, relay the outbox, clean expired rows."""

from __future__ import annotations

import json
import logging
import time
from datetime import UTC

from catchup.adapters.postgres.store import Store
from catchup.application.ports import Community, Events, Messages
from catchup.application.prompts import SEGMENT_VERSION
from catchup.application.service import CatchupService
from catchup.application.summarizer import Summarizer
from catchup.domain.digest import is_closed, segment_no
from catchup.metrics import metrics

log = logging.getLogger("catchup.worker")

# The newest closed segments of a channel worth warming (≈ MAX_LOOKBACK).
WARM_DEPTH = 6


class Warmer:
    def __init__(self, *, store: Store, community: Community, messages: Messages, summarizer: Summarizer) -> None:
        self.store, self.community, self.messages, self.summarizer = store, community, messages, summarizer

    async def run_once(self, *, budget: int = 20) -> int:
        """Summarise up to `budget` closed segments missing from the cache, in
        communities someone opened in the last 7 days. Communities with AI
        off lose their cached summaries and digests."""
        done = 0
        for cid in await self.store.recent_communities():
            if done >= budget:
                break
            try:
                d = await self.community.list_channels(cid)
            except Exception:
                metrics.dependency_errors.labels("community").inc()
                continue
            if not d.ai_enabled or d.community_state != "ACTIVE":
                await self.store.purge_community(cid)
                continue
            channels = [c for c, state in d.channels if state == "ACTIVE" and c not in d.ai_disabled_channel_ids]
            if not channels:
                continue
            try:
                last = await self.messages.last_seqs(channels)
            except Exception:
                metrics.dependency_errors.labels("messaging").inc()
                continue
            for ch, last_seq in last.items():
                newest = segment_no(last_seq)
                closed = [n for n in range(max(0, newest - WARM_DEPTH), newest + 1) if is_closed(n, last_seq)]
                for no in await self.store.missing_closed(ch, closed, SEGMENT_VERSION):
                    if done >= budget:
                        break
                    if await self.summarizer.summarize(cid, ch, no, last_seq, source="warmer") is not None:
                        done += 1
        metrics.warmer_last.set(time.time())
        return done


class Daily:
    def __init__(self, *, store: Store, service: CatchupService) -> None:
        self.store, self.service = store, service

    async def run_once(self) -> int:
        await self.store.schedule_daily()
        runs = await self.store.claim_daily()
        for run in runs:
            await self.service.run_daily(run)
        return len(runs)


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
