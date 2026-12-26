"""Detector (AI-3 §3.1), pull mode: poll Messaging for channels whose mode is
not OFF, read new messages after the stored cursor, queue questions.

Until the `glitch-local-qa` queue exists (Terraform on LocalStack, owner
approval) this is the only event source. Re-polling is safe: questions are
idempotent on message_id and the cursor only moves forward.
"""

from __future__ import annotations

import logging
from collections import defaultdict
from dataclasses import dataclass

from glitch_ai.clients.messaging import MessageRow
from qa.adapters.postgres.store import ChannelConfig, Store
from qa.application.llm import LlmError
from qa.application.ports import Community, Llm, Messages
from qa.application.prompts import CLASSIFY_SYSTEM, classify_user
from qa.domain.answer import CLASSIFY_SCHEMA, PUBLIC_REPLY
from qa.domain.detect import detect
from qa.metrics import metrics

log = logging.getLogger("qa.detector")

PAGE = 200
_GONE = ("DELETING", "DELETED")
MAX_PAGES_PER_POLL = 5  # bounds one channel's share of a poll; the rest waits for the next one


@dataclass
class PollResult:
    channels: int = 0
    scanned: int = 0
    queued: int = 0


class Detector:
    def __init__(self, *, store: Store, messages: Messages, community: Community, llm: Llm) -> None:
        self.store = store
        self.messages = messages
        self.community = community
        self.llm = llm

    async def poll_once(self) -> PollResult:
        out = PollResult()
        configs = await self.store.active_configs()
        if not configs:
            return out
        ids = [c.channel_id for c in configs]
        last = await self.messages.last_seqs(ids)
        cursors = await self.store.cursors(ids)
        consent = await self._consent({c.community_id for c in configs})
        for cfg in configs:
            head = last.get(cfg.channel_id, 0)
            if cfg.channel_id not in cursors:
                # Enabled before cursors existed: start at the head, never scan history.
                await self.store.advance_cursor(cfg.channel_id, head)
                continue
            cursor = cursors[cfg.channel_id]
            if head <= cursor:
                continue
            out.channels += 1
            allowed = cfg.channel_id in consent.get(cfg.community_id, frozenset())
            try:
                await self._scan(cfg, cursor, allowed, out)
            except Exception:
                metrics.dependency_errors.labels("messaging").inc()
                log.warning("scan failed", exc_info=True)
        return out

    async def _consent(self, community_ids: set[str]) -> dict[str, frozenset[str]]:
        """Channels where the community allows AI (settings.ai) and the channel did not opt out."""
        out: dict[str, frozenset[str]] = defaultdict(frozenset)
        for cid in community_ids:
            try:
                d = await self.community.list_channels(cid)
            except Exception:
                metrics.dependency_errors.labels("community").inc()
                continue  # fail closed: nothing from this community this poll
            if d.ai_enabled and d.community_state not in _GONE:
                live = {ch for ch, state in d.channels if state not in _GONE}
                out[cid] = frozenset(live - d.ai_disabled_channel_ids)
        return out

    async def _scan(self, cfg: ChannelConfig, cursor: int, allowed: bool, out: PollResult) -> None:
        after = cursor
        for _ in range(MAX_PAGES_PER_POLL):
            page = await self.messages.range(cfg.channel_id, after, limit=PAGE)
            for row in page.items:
                out.scanned += 1
                if allowed and await self._consider(cfg, row):
                    out.queued += 1
                after = max(after, row.seq)
            await self.store.advance_cursor(cfg.channel_id, after)
            if page.next_after_seq is None or not page.items:
                return

    async def _consider(self, cfg: ChannelConfig, row: MessageRow) -> bool:
        d = detect(row)
        score = d.score
        if d.verdict == "skip":
            metrics.detected.labels(d.reason or "skip").inc()
            return False
        if d.verdict == "ambiguous":
            if not await self._classify(row.body or ""):
                metrics.detected.labels("classified_no").inc()
                return False
            score = max(score, 0.6)
        if not row.author_id:
            return False
        delay = cfg.public_delay_s if cfg.mode == PUBLIC_REPLY else 0
        created = await self.store.insert_question(
            message_id=row.id,
            community_id=cfg.community_id,
            channel_id=cfg.channel_id,
            asker_id=row.author_id,
            seq=row.seq,
            mode=cfg.mode,
            score=score,
            delay_s=delay,
        )
        metrics.detected.labels("question" if created else "duplicate").inc()
        return created

    async def _classify(self, body: str) -> bool:
        try:
            res = await self.llm.json(
                "qa.classify", system=CLASSIFY_SYSTEM, user=classify_user(body), schema=CLASSIFY_SCHEMA
            )
        except LlmError:
            return False  # fail quiet: an unclassified message is not a question
        return bool(res.parsed.get("is_question"))
