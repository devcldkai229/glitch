"""Shared segment summaries (AI-5 §1): one channel x one fixed 50-seq
segment, summarised once and reused by every reader of that channel.

A closed segment is immutable and cached 30 days; the open (newest) one is
cached 5 minutes. Deleted or hidden messages are never sent to the model.
"""

from __future__ import annotations

import asyncio
import logging
from dataclasses import dataclass

from catchup.adapters.postgres.store import Segment, Store
from catchup.application.llm import LlmError
from catchup.application.ports import Llm, Messages
from catchup.application.prompts import SEGMENT_VERSION, segment_system, segment_user
from catchup.domain.digest import (
    MENTION_RE,
    SEGMENT_SCHEMA,
    Item,
    build_meta,
    is_closed,
    segment_bounds,
    segment_items,
    source_hash,
)
from catchup.metrics import metrics

log = logging.getLogger("catchup.segments")

CLOSED_TTL_S = 30 * 86_400
OPEN_TTL_S = 300
FAILED_TTL_S = 120  # a failed summary is retried after this
MAX_BODY = 400


@dataclass(frozen=True)
class SegmentView:
    channel_id: str
    segment_no: int
    items: list[Item]
    meta: dict[str, object]
    quiet: bool


def view(seg: Segment) -> SegmentView:
    items = [
        Item(channel_id=seg.channel_id, kind=str(i["kind"]), text=str(i["text"]), message_ids=list(i["message_ids"]))
        for i in seg.summary.get("items", [])
    ]
    return SegmentView(seg.channel_id, seg.segment_no, items, seg.meta, bool(seg.summary.get("quiet")))


class Summarizer:
    def __init__(self, *, store: Store, messages: Messages, llm: Llm, language: str = "vi") -> None:
        self.store, self.messages, self.llm, self.language = store, messages, llm, language
        self._locks: dict[tuple[str, int], asyncio.Lock] = {}

    def _lock(self, key: tuple[str, int]) -> asyncio.Lock:
        if len(self._locks) > 4096:
            self._locks = {k: v for k, v in self._locks.items() if v.locked()}
        return self._locks.setdefault(key, asyncio.Lock())

    async def ensure(
        self, community_id: str, channel_id: str, numbers: list[int], last_seq: int, *, source: str
    ) -> dict[int, SegmentView]:
        """Summaries for these segments: cached ones, the rest summarised now.
        An open segment cached for fewer messages than exist now is redone."""
        cached = await self.store.segments(channel_id, numbers, SEGMENT_VERSION)
        out: dict[int, SegmentView] = {}
        for no in numbers:
            seg = cached.get(no)
            want_to = min(segment_bounds(no)[1], last_seq)
            if seg is not None and (seg.is_closed or seg.seq_to >= want_to):
                metrics.segments.labels(source, "cached").inc()
                out[no] = view(seg)
                continue
            got = await self.summarize(community_id, channel_id, no, last_seq, source=source)
            if got is not None:
                out[no] = got
        return out

    async def summarize(
        self, community_id: str, channel_id: str, no: int, last_seq: int, *, source: str
    ) -> SegmentView | None:
        async with self._lock((channel_id, no)):
            # Another request may have finished it while this one waited.
            again = (await self.store.segments(channel_id, [no], SEGMENT_VERSION)).get(no)
            if again is not None and (again.is_closed or again.seq_to >= min(segment_bounds(no)[1], last_seq)):
                metrics.segments.labels(source, "cached").inc()
                return view(again)
            return await self._summarize(community_id, channel_id, no, last_seq, source=source)

    async def _summarize(
        self, community_id: str, channel_id: str, no: int, last_seq: int, *, source: str
    ) -> SegmentView | None:
        first, last = segment_bounds(no)
        page = await self.messages.range(channel_id, first - 1, before_seq=last + 1, limit=200, reactions=True)
        rows = [r for r in page.items if first <= r.seq <= last]
        if not rows:
            return None
        seq_to = max(r.seq for r in rows)
        closed = is_closed(no, last_seq)
        by_id = {r.id: r for r in rows}
        missing = [r.reply_to_id for r in rows if r.reply_to_id and r.reply_to_id not in by_id]
        reply_authors = {r.id: r.author_id for r in rows}
        if missing:
            try:
                for mid, row in (await self.messages.batch_get(missing[:50])).items():
                    reply_authors[mid] = row.author_id
            except Exception:
                metrics.dependency_errors.labels("messaging").inc()
        meta = build_meta(rows, reply_authors)
        visible = [r for r in rows if r.visible and r.kind in ("USER", "TEXT", "BOT")]
        labels: dict[str, str] = {}
        lines: list[tuple[str, str, str]] = []
        refs: dict[str, str] = {}
        for n, r in enumerate(visible, start=1):
            who = labels.setdefault(r.author_id or "", f"U{len(labels) + 1}")
            text = MENTION_RE.sub(lambda m: "@" + labels.get(m.group(1).lower(), "member"), r.body or "")
            refs[f"M{n}"] = r.id
            lines.append((f"M{n}", who, " ".join(text.split())[:MAX_BODY]))
        model_id: str | None = None
        items: list[Item]
        if not lines:
            items, quiet = [], True
            outcome = "quiet"
        else:
            try:
                res = await self.llm.json(
                    "catchup.segment",
                    system=segment_system(self.language),
                    user=segment_user(lines),
                    schema=SEGMENT_SCHEMA,
                )
            except LlmError:
                metrics.segments.labels(source, "failed").inc()
                log.warning("segment summary failed", extra={"segment_no": no})
                return None
            items, quiet = segment_items(res.parsed, refs, channel_id)
            model_id = res.model_id
            outcome = "quiet" if quiet else "summarized"
        summary = {
            "quiet": quiet,
            "items": [{"kind": i.kind, "text": i.text, "message_ids": i.message_ids} for i in items],
        }
        await self.store.put_segment(
            channel_id=channel_id,
            segment_no=no,
            prompt_version=SEGMENT_VERSION,
            community_id=community_id,
            seq_from=first,
            seq_to=seq_to,
            is_closed=closed,
            summary=summary,
            meta=meta,
            source_hash=source_hash(rows),
            model_id=model_id,
            ttl_s=CLOSED_TTL_S if closed else OPEN_TTL_S,
        )
        metrics.segments.labels(source, outcome).inc()
        return SegmentView(channel_id, no, items, meta, quiet)
