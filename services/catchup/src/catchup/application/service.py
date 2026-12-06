"""Catch-up use cases (contracts/catchup-api.md).

The actor is always the verified user. Every serve re-checks what the user
may read now (Community ReadableChannels) and drops entries resting on a
deleted or hidden message (AI-5 §4), cache hits included.
"""

from __future__ import annotations

import asyncio
import logging
import time as clock
from collections.abc import Awaitable, Callable, Sequence
from datetime import UTC, date, datetime, time
from typing import Any
from zoneinfo import ZoneInfo, ZoneInfoNotFoundError

from catchup.adapters.postgres.store import DailyRun, Settings, Store
from catchup.application.llm import LlmError
from catchup.application.ports import Community, Cursors, Llm, Messages
from catchup.application.prompts import COMPOSE_VERSION, SEGMENT_VERSION, compose_system, compose_user
from catchup.application.summarizer import Summarizer
from catchup.domain.digest import (
    COMPOSE_SCHEMA,
    FEEDBACK_REASONS,
    LANGUAGES,
    MIN_UNREAD,
    REBUILD_DROP_SHARE,
    Digest,
    Item,
    UnreadRange,
    apply_compose,
    cited_ids,
    fallback_digest,
    filter_payload,
    ranges_hash,
    rank,
    score_item,
    unread_ranges,
)
from catchup.metrics import metrics
from glitch_ai.clients.community import READ_NEED
from glitch_ai.ids import uuid7

log = logging.getLogger("catchup.service")

DIGEST_TTL_S = 7 * 86_400
MAX_CHANNELS = 30  # channels of one digest (most unread first)
MAX_OVERVIEW = 50
DAILY_COMMUNITIES = 3
SEGMENT_PARALLEL = 4

Emit = Callable[[str, dict[str, Any]], Awaitable[None]]


class NotFoundError(Exception):
    pass


class AiDisabled(Exception):
    pass


class InvalidInput(Exception):
    pass


def _readable_ai(r: Any) -> set[str]:
    return set(r.ai_channel_ids)


class CatchupService:
    def __init__(
        self,
        *,
        store: Store,
        community: Community,
        messages: Messages,
        cursors: Cursors,
        llm: Llm,
        summarizer: Summarizer,
    ) -> None:
        self.store, self.community, self.messages = store, community, messages
        self.cursors, self.llm, self.summarizer = cursors, llm, summarizer

    # -- scope -----------------------------------------------------------------
    async def _scope(self, user_id: str, community_id: str) -> tuple[set[str], list[UnreadRange]]:
        readable = await self.community.readable_channels(user_id, community_id)
        if not readable.channel_ids:
            raise NotFoundError  # not a member (or nothing readable): no existence leak
        if not readable.ai_enabled:
            raise AiDisabled
        channels = _readable_ai(readable)
        if not channels:
            return channels, []
        states = await self.cursors.read_states(user_id, sorted(channels))
        ranges = unread_ranges((s.channel_id, s.last_seq, s.last_read_seq) for s in states if s.channel_id in channels)
        return channels, ranges[:MAX_CHANNELS]

    async def _announcements(self, user_id: str, channel_ids: Sequence[str]) -> set[str]:
        sem = asyncio.Semaphore(8)

        async def one(cid: str) -> str | None:
            async with sem:
                try:
                    d = await self.community.check(user_id, cid, READ_NEED)
                except Exception:
                    metrics.dependency_errors.labels("community").inc()
                    return None
            return cid if d.allowed and d.channel_type == "ANNOUNCEMENT" else None

        return {c for c in await asyncio.gather(*(one(c) for c in channel_ids)) if c}

    async def _gone(self, payload: dict[str, Any]) -> set[str]:
        ids = cited_ids(payload)
        if not ids:
            return set()
        rows = await self.messages.batch_get(ids)
        return {m for m in ids if m not in rows or not rows[m].visible}

    # -- #1 catch-up -------------------------------------------------------------
    async def catchup(
        self,
        user_id: str,
        community_id: str,
        *,
        kind: str = "ON_DEMAND",
        emit: Emit | None = None,
        touch: bool = True,
    ) -> dict[str, Any]:
        started = clock.monotonic()
        try:
            out = await self._catchup(user_id, community_id, kind=kind, emit=emit, touch=touch)
        finally:
            metrics.digest_seconds.labels(kind).observe(clock.monotonic() - started)
        return out

    async def _catchup(
        self, user_id: str, community_id: str, *, kind: str, emit: Emit | None, touch: bool
    ) -> dict[str, Any]:
        channels, ranges = await self._scope(user_id, community_id)
        if touch:
            await self.store.touch_open(user_id, [community_id])
        total = sum(r.count for r in ranges)
        scope = {"channels": [{"channel_id": r.channel_id, "unread": r.count} for r in ranges], "unread_total": total}
        if emit:
            await emit("scope", scope)
        base = {
            "community_id": community_id,
            "kind": kind,
            "unread_total": total,
            "covered": [{"channel_id": r.channel_id, "from_seq": r.after_seq + 1, "to_seq": r.to_seq} for r in ranges],
        }
        if total < MIN_UNREAD:
            metrics.digests.labels(kind, "quiet").inc()
            return {**base, "digest_id": None, "quiet": True, "highlights": [], "for_you": [], "channels": []}

        rhash = ranges_hash(ranges)
        cached = await self.store.cached_digest(user_id, community_id, kind, rhash)
        if cached is not None:
            served, share = filter_payload(cached.payload, channels, await self._gone(cached.payload))
            if share <= REBUILD_DROP_SHARE:
                metrics.digests.labels(kind, "cached").inc()
                return {**served, "digest_id": cached.id}
            metrics.citations_dropped.labels("serve").inc()

        settings = await self.store.get_settings(user_id)
        items = await self._items(user_id, community_id, ranges, emit)
        if not items:
            metrics.digests.labels(kind, "quiet").inc()
            return {**base, "digest_id": None, "quiet": True, "highlights": [], "for_you": [], "channels": []}
        top = rank(items)
        digest, model, tokens = await self._compose(top, settings.language)
        unread = {r.channel_id: r.count for r in ranges}
        payload = {
            **base,
            "quiet": False,
            "generated_by": "model" if model else "fallback",
            "highlights": digest.highlights,
            "for_you": digest.for_you,
            "channels": [{**c, "unread": unread.get(c["channel_id"], 0)} for c in digest.channels],
        }
        row = await self.store.save_digest(
            digest_id=str(uuid7()),
            user_id=user_id,
            community_id=community_id,
            kind=kind,
            rhash=rhash,
            payload=payload,
            model_id=model,
            prompt_version=COMPOSE_VERSION,
            input_tokens=tokens[0],
            output_tokens=tokens[1],
            ttl_s=DIGEST_TTL_S,
        )
        metrics.digests.labels(kind, "ready" if model else "fallback").inc()
        served, _ = filter_payload(row.payload, channels, await self._gone(row.payload))
        return {**served, "digest_id": row.id}

    async def _items(self, user_id: str, community_id: str, ranges: list[UnreadRange], emit: Emit | None) -> list[Item]:
        announcements = await self._announcements(user_id, [r.channel_id for r in ranges])
        sem = asyncio.Semaphore(SEGMENT_PARALLEL)
        items: list[Item] = []

        async def channel(r: UnreadRange) -> None:
            async with sem:
                views = await self.summarizer.ensure(
                    community_id, r.channel_id, r.segments(), r.to_seq, source="request"
                )
            found: list[Item] = []
            for v in views.values():
                if v.quiet:
                    continue
                seqs: dict[str, int] = v.meta.get("seq", {})  # type: ignore[assignment]
                for it in v.items:
                    # Only what this reader has not read yet.
                    if max((seqs.get(m, 0) for m in it.message_ids), default=0) <= r.after_seq:
                        continue
                    score, for_me = score_item(it, v.meta, user_id, announcement=r.channel_id in announcements)
                    found.append(
                        Item(
                            channel_id=it.channel_id,
                            kind=it.kind,
                            text=it.text,
                            message_ids=list(it.message_ids),
                            score=score,
                            for_me=for_me,
                        )
                    )
            items.extend(found)
            if emit and found:
                await emit(
                    "channel",
                    {
                        "channel_id": r.channel_id,
                        "bullets": [{"text": i.text, "message_ids": i.message_ids} for i in found[:5]],
                    },
                )

        await asyncio.gather(*(channel(r) for r in ranges))
        return items

    async def _compose(
        self, top: list[Item], language: str
    ) -> tuple[Digest, str | None, tuple[int | None, int | None]]:
        try:
            res = await self.llm.json(
                "catchup.compose", system=compose_system(language), user=compose_user(top), schema=COMPOSE_SCHEMA
            )
        except LlmError:
            log.warning("compose failed; serving the deterministic digest")
            return fallback_digest(top), None, (None, None)
        digest = apply_compose(res.parsed, top)
        if digest.dropped_refs:
            metrics.citations_dropped.labels("compose").inc(digest.dropped_refs)
        if not digest.highlights and not digest.channels:
            return fallback_digest(top), None, (res.input_tokens, res.output_tokens)
        return digest, res.model_id, (res.input_tokens, res.output_tokens)

    # -- #2 overview (code only, no model) -------------------------------------------
    async def overview(self, user_id: str, community_ids: Sequence[str]) -> list[dict[str, Any]]:
        ids = list(dict.fromkeys(community_ids))
        if not ids or len(ids) > MAX_OVERVIEW:
            raise InvalidInput("community_ids")
        sem = asyncio.Semaphore(6)

        async def one(cid: str) -> dict[str, Any] | None:
            async with sem:
                try:
                    readable = await self.community.readable_channels(user_id, cid)
                except Exception:
                    metrics.dependency_errors.labels("community").inc()
                    return None
                if not readable.channel_ids:
                    return None
                states = await self.cursors.read_states(user_id, sorted(readable.channel_ids))
            ranges = unread_ranges(
                (s.channel_id, s.last_seq, s.last_read_seq) for s in states if s.channel_id in readable.channel_ids
            )
            mentions = await self._cached_mentions(user_id, ranges[:10], _readable_ai(readable))
            return {
                "community_id": cid,
                "unread": sum(r.count for r in ranges),
                "channels_with_unread": len(ranges),
                "mentions": mentions,
                "ai_enabled": bool(readable.ai_enabled),
                "worth_catching_up": bool(readable.ai_enabled) and sum(r.count for r in ranges) >= MIN_UNREAD,
            }

        rows = [r for r in await asyncio.gather(*(one(c) for c in ids)) if r is not None]
        await self.store.touch_open(user_id, [r["community_id"] for r in rows])
        return rows

    async def _cached_mentions(self, user_id: str, ranges: Sequence[UnreadRange], ai: set[str]) -> int:
        """Mentions of the user in already summarised segments (no model call)."""
        n = 0
        for r in ranges:
            if r.channel_id not in ai:
                continue
            segs = await self.store.segments(r.channel_id, r.segments(), SEGMENT_VERSION)
            for s in segs.values():
                seq = s.meta.get("seq", {})
                for mid, users in s.meta.get("mentions", {}).items():
                    if user_id in users and seq.get(mid, 0) > r.after_seq:
                        n += 1
        return n

    # -- #6 settings -------------------------------------------------------------------
    async def get_settings(self, user_id: str) -> Settings:
        return await self.store.get_settings(user_id)

    async def put_settings(
        self,
        user_id: str,
        *,
        daily_enabled: bool,
        delivery_local_time: str,
        timezone: str,
        language: str,
        if_match: int | None,
    ) -> Settings:
        try:
            hh, mm = (int(x) for x in delivery_local_time.split(":", 1))
            at = time(hh, mm)
        except (ValueError, TypeError) as e:
            raise InvalidInput("delivery_local_time") from e
        if at > time(23, 45) or at.minute % 15:
            raise InvalidInput("delivery_local_time")
        try:
            ZoneInfo(timezone)
        except (ZoneInfoNotFoundError, ValueError) as e:
            raise InvalidInput("timezone") from e
        if language not in LANGUAGES:
            raise InvalidInput("language")
        return await self.store.put_settings(
            user_id,
            daily_enabled=daily_enabled,
            delivery_local_time=at,
            timezone=timezone,
            language=language,
            expected_version=if_match,
        )

    # -- #7 feedback ---------------------------------------------------------------------
    async def feedback(self, user_id: str, digest_id: str, rating: int, reason: str | None) -> None:
        if rating not in (-1, 1) or (reason is not None and reason not in FEEDBACK_REASONS):
            raise InvalidInput("feedback")
        d = await self.store.get_digest(digest_id)
        if d is None or d.user_id != user_id:
            raise NotFoundError
        await self.store.record_feedback(digest_id, user_id, rating, reason)
        metrics.feedback.labels("up" if rating > 0 else "down").inc()

    # -- #5 daily digest -----------------------------------------------------------------
    async def daily(self, user_id: str, local_date: date) -> dict[str, Any]:
        run = await self.store.daily_run(user_id, local_date)
        if run is None:
            return {"date": local_date.isoformat(), "state": "NONE", "digests": []}
        out = []
        for d in await self.store.digests_by_ids(run.digest_ids):
            if d.user_id != user_id:
                continue
            try:
                readable = await self.community.readable_channels(user_id, d.community_id)
            except Exception:
                metrics.dependency_errors.labels("community").inc()
                continue
            if not readable.channel_ids or not readable.ai_enabled:
                continue  # left the community or AI turned off since
            served, _ = filter_payload(d.payload, _readable_ai(readable), await self._gone(d.payload))
            out.append({**served, "digest_id": d.id})
        return {"date": local_date.isoformat(), "state": run.state, "digests": out}

    async def run_daily(self, run: DailyRun, *, max_attempts: int = 3) -> str:
        """Worker: up to 3 communities with the most unread, one digest each,
        then catchup.digest_ready in the same transaction as DONE."""
        try:
            candidates: list[tuple[int, str]] = []
            for cid in await self.store.user_communities(run.user_id):
                try:
                    _, ranges = await self._scope(run.user_id, cid)
                except (NotFoundError, AiDisabled):
                    continue
                total = sum(r.count for r in ranges)
                if total >= MIN_UNREAD:
                    candidates.append((total, cid))
            ids: list[str] = []
            communities: list[str] = []
            for _, cid in sorted(candidates, reverse=True)[:DAILY_COMMUNITIES]:
                d = await self.catchup(run.user_id, cid, kind="DAILY", touch=False)
                if d.get("digest_id") and not d.get("quiet"):
                    ids.append(str(d["digest_id"]))
                    communities.append(cid)
            if not ids:
                await self.store.finish_daily(run, "SKIPPED")
                metrics.daily.labels("skipped").inc()
                return "SKIPPED"
            event = {
                "id": str(uuid7()),
                "event_type": "catchup.digest_ready",
                "community_id": communities[0],
                "payload": {
                    "user_id": run.user_id,
                    "local_date": run.local_date.isoformat(),
                    "digest_ids": ids,
                    "community_ids": communities,
                },
            }
            await self.store.finish_daily(run, "DONE", ids, event)
            metrics.daily.labels("done").inc()
            return "DONE"
        except Exception:
            log.warning("daily digest failed", exc_info=True)
            if run.attempts >= max_attempts:
                await self.store.finish_daily(run, "FAILED")
                metrics.daily.labels("failed").inc()
                return "FAILED"
            await self.store.release_daily(run)
            metrics.daily.labels("retry").inc()
            return "RETRY"


def today_for(tz: str) -> date:
    try:
        return datetime.now(ZoneInfo(tz)).date()
    except (ZoneInfoNotFoundError, ValueError):
        return datetime.now(UTC).date()
