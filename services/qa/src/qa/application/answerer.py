"""Answer worker (AI-3 §3.2): claim due questions, gather evidence inside the
Q5 scope, ask the model, validate in code, deliver privately or publicly.

Rules enforced here:
- Q3: PUBLIC_REPLY waits `public_delay_s`; a human reply in the meantime wins.
- Q4: no evidence -> no model call; low fused confidence -> silence.
- Q5: evidence and cards come only from the scope of the mode.
- Idempotency: one suggestion per question (unique message_id) and the bot
  message's client_message_id is the suggestion id.
"""

from __future__ import annotations

import asyncio
import logging
import time
from dataclasses import dataclass
from typing import Any

from glitch_ai.clients.errors import AuthorityUnavailable
from glitch_ai.clients.http import NotFound, Unavailable
from glitch_ai.clients.messaging import MessageRow
from glitch_ai.ids import uuid7
from qa.adapters.es.cards import CardHit
from qa.adapters.outbound.clients import BotRejected, Evidence
from qa.adapters.postgres.store import Card, NewSuggestion, Question, Store, Suggestion
from qa.application.llm import LlmError
from qa.application.ports import Bot, Cards, Community, Llm, Messages, Realtime, Retriever
from qa.application.prompts import ANSWER_SYSTEM, ANSWER_VERSION, answer_user
from qa.domain.answer import (
    ANSWER_SCHEMA,
    OFF,
    PUBLIC_REPLY,
    SUGGEST,
    card_strength,
    check_citations,
    evidence_scope,
    fused_confidence,
    public_safe,
    retrieval_strength,
    strip_refs,
)
from qa.domain.detect import ASSISTANT_USER_ID
from qa.metrics import metrics

log = logging.getLogger("qa.answerer")

MAX_ATTEMPTS = 3
CLAIM_BATCH = 20
EVIDENCE_K = 6
CARDS_K = 3


@dataclass(frozen=True)
class Outcome:
    state: str  # SUGGESTED | SKIPPED | ANSWERED_BY_HUMAN
    reason: str = ""


class Retry(Exception):
    """A dependency failed; try again later."""


def suggestion_event(s: Suggestion) -> dict[str, Any]:
    """Realtime payload (§5): ids and the answer only, never other users' text."""
    return {
        "message_id": s.message_id,
        "suggestion_id": s.id,
        "answer_md": s.answer_md,
        "sources": [
            {"ref": e.get("ref"), "message_id": e.get("message_id"), "channel_id": e.get("channel_id")}
            for e in s.evidence
        ],
        "confidence": s.confidence,
        "mode": s.mode,
    }


def human_answered(rows: list[MessageRow], q: Question) -> bool:
    for r in rows:
        if not r.visible or r.kind != "USER" or r.author_id in (None, q.asker_id, ASSISTANT_USER_ID):
            continue
        if q.message_id in (r.reply_to_id, r.thread_root_id):
            return True
    return False


class Answerer:
    def __init__(
        self,
        *,
        store: Store,
        messages: Messages,
        community: Community,
        retriever: Retriever,
        cards: Cards,
        llm: Llm,
        bot: Bot,
        realtime: Realtime,
    ) -> None:
        self.store = store
        self.messages = messages
        self.community = community
        self.retriever = retriever
        self.cards = cards
        self.llm = llm
        self.bot = bot
        self.realtime = realtime

    async def run_once(self) -> int:
        qs = await self.store.claim_due(limit=CLAIM_BATCH)
        for q in qs:
            await self.handle(q)
        return len(qs)

    async def handle(self, q: Question) -> Outcome | None:
        started = time.monotonic()
        try:
            out = await self._answer(q)
        except (Retry, LlmError, AuthorityUnavailable, Unavailable) as e:
            dep = "llm" if isinstance(e, LlmError) else "dependency"
            metrics.dependency_errors.labels(dep).inc()
            if q.attempts >= MAX_ATTEMPTS:
                await self.store.finish_question(q.message_id, "FAILED", dep)
                metrics.answers.labels(q.mode, "failed").inc()
            else:
                await self.store.retry_question(q.message_id, 30 * q.attempts)
            return None
        except Exception:
            log.exception("answer failed")
            await self.store.finish_question(q.message_id, "FAILED", "error")
            metrics.answers.labels(q.mode, "failed").inc()
            return None
        if out.state != "SUGGESTED" or out.reason == "duplicate":
            await self.store.finish_question(q.message_id, out.state, out.reason or None)
        metrics.answers.labels(q.mode, out.reason or out.state.lower()).inc()
        metrics.answer_seconds.observe(time.monotonic() - started)
        return out

    async def _answer(self, q: Question) -> Outcome:
        cfg = await self.store.get_config(q.channel_id)
        if cfg is None or cfg.mode == OFF:
            return Outcome("SKIPPED", "disabled")
        mode = cfg.mode
        rows = await self.messages.batch_get([q.message_id])
        question = rows.get(q.message_id)
        if question is None or not question.visible or question.channel_id != q.channel_id:
            return Outcome("SKIPPED", "question_gone")

        readable = await self.community.readable_channels(q.asker_id, q.community_id)
        shared = await self.community.member_channels(q.community_id) if mode == PUBLIC_REPLY else frozenset()
        scope = evidence_scope(mode, q.channel_id, readable.ai_channel_ids, shared)
        if not scope:
            return Outcome("SKIPPED", "no_access")

        page = await self.messages.range(q.channel_id, q.seq, limit=200)
        if mode == PUBLIC_REPLY and human_answered(page.items, q):
            return Outcome("ANSWERED_BY_HUMAN")

        query = question.body or ""
        evidence, cards = await self._gather(q, query, scope)
        if not evidence and not cards:
            return Outcome("SKIPPED", "no_evidence")  # Q4: no model call

        refs_e = {f"E{i}": e for i, e in enumerate(evidence, 1)}
        refs_k = {f"K{i}": c for i, (c, _) in enumerate(cards, 1)}
        card_scores = {f"K{i}": s for i, (_, s) in enumerate(cards, 1)}
        prompt = answer_user(
            query,
            [(ref, e.text) for ref, e in refs_e.items()],
            [(ref, f"{c.title}\n{c.question_canonical}\n{c.answer_md}") for ref, c in refs_k.items()],
        )
        res = await self.llm.json("qa.answer", system=ANSWER_SYSTEM, user=prompt, schema=ANSWER_SCHEMA)
        p = res.parsed
        if not p.get("answerable"):
            return Outcome("SKIPPED", "unanswerable")
        checked = check_citations(str(p.get("answer_md") or ""), [*refs_e, *refs_k])
        if checked is None:
            metrics.citations_dropped.labels("no_valid_citation").inc()
            return Outcome("SKIPPED", "no_citation")
        try:
            model_conf = float(p.get("confidence") or 0.0)
        except (TypeError, ValueError):
            model_conf = 0.0
        conf = fused_confidence(
            model_conf,
            retrieval=retrieval_strength(max((refs_e[r].score for r in checked.cited if r in refs_e), default=0.0)),
            card=card_strength(max((card_scores[r] for r in checked.cited if r in card_scores), default=0.0)),
        )
        if conf < cfg.min_confidence:
            return Outcome("SKIPPED", "low_confidence")

        sources: list[dict[str, Any]] = []
        for ref in checked.cited:
            if ref in refs_e:
                e = refs_e[ref]
                mid = e.anchor_message_id or (e.message_ids[0] if e.message_ids else None)
                sources.append({"ref": ref, "message_id": mid, "channel_id": e.channel_id})
            else:
                c = refs_k[ref]
                first = c.source_message_ids[0] if c.source_message_ids else None
                sources.append({"ref": ref, "card_id": c.id, "message_id": first, "channel_id": c.channel_id})
        if mode == PUBLIC_REPLY and any(s["channel_id"] != q.channel_id for s in sources):
            # The model took seconds: a cited channel may have been closed to someone meanwhile.
            shared = await self.community.member_channels(q.community_id)
            if not public_safe(q.channel_id, [s["channel_id"] for s in sources], shared):
                return Outcome("SKIPPED", "scope_changed")
        saved = await self.store.save_suggestion(
            NewSuggestion(
                id=uuid7(),
                message_id=q.message_id,
                community_id=q.community_id,
                channel_id=q.channel_id,
                asker_id=q.asker_id,
                mode=mode,
                answer_md=checked.text,
                confidence=conf,
                evidence=sources,
                card_ids=[refs_k[r].id for r in checked.cited if r in refs_k],
                provider=res.provider,
                model_id=res.model_id,
                prompt_version=ANSWER_VERSION,
                input_tokens=res.input_tokens,
                output_tokens=res.output_tokens,
            )
        )
        if saved is None:
            return Outcome("SUGGESTED", "duplicate")
        await self._deliver(saved)
        return Outcome("SUGGESTED")

    async def _gather(
        self, q: Question, query: str, scope: list[str]
    ) -> tuple[list[Evidence], list[tuple[Card, float]]]:
        async def cards() -> list[CardHit]:
            try:
                vec = await self.llm.embed_query(query)
                return await self.cards.search(
                    community_id=q.community_id, channel_ids=scope, vector=vec, text=query, k=CARDS_K
                )
            except Exception:
                metrics.dependency_errors.labels("elasticsearch").inc()
                return []

        async def retrieve() -> list[Evidence]:
            try:
                return await self.retriever.retrieve(q.asker_id, q.community_id, query, channel_ids=scope, k=EVIDENCE_K)
            except NotFound:
                return []
            except (Unavailable, AuthorityUnavailable) as e:
                raise Retry("search") from e

        hits, found = await asyncio.gather(cards(), retrieve())
        in_scope = set(scope)
        # The question's own conversation is not evidence for itself.
        evidence = [e for e in found if e.channel_id in in_scope and q.message_id not in e.message_ids]
        return evidence, await self._usable_cards(q, hits, in_scope)

    async def _usable_cards(self, q: Question, hits: list[CardHit], scope: set[str]) -> list[tuple[Card, float]]:
        """Postgres decides: PUBLISHED, same community, channel in scope, and
        every source message still visible (a deleted source makes it STALE)."""
        if not hits:
            return []
        by_id = await self.store.cards_by_ids([h.card_id for h in hits])
        kept = [
            (by_id[h.card_id], h.score)
            for h in hits
            if h.card_id in by_id
            and by_id[h.card_id].status == "PUBLISHED"
            and by_id[h.card_id].community_id == q.community_id
            and by_id[h.card_id].channel_id in scope
        ]
        if not kept:
            return []
        source_ids = [s for c, _ in kept for s in c.source_message_ids]
        rows = await self.messages.batch_get(source_ids)
        usable: list[tuple[Card, float]] = []
        for card, score in kept:
            if all(rows.get(s) is not None and rows[s].visible for s in card.source_message_ids):
                usable.append((card, score))
                continue
            for cid in await self.store.set_cards_status([card.id], "STALE", only_from=["PUBLISHED"]):
                await self.cards.set_status(cid, card.community_id, "STALE")
                metrics.cards.labels("stale").inc()
        return usable

    async def _deliver(self, s: Suggestion) -> None:
        if s.mode == SUGGEST:
            await self.realtime.suggestion(s.asker_id, s.channel_id, s.community_id, suggestion_event(s))
            return
        await publish_bot(self.bot, self.store, self.realtime, s, state="DELIVERED")


async def publish_bot(bot: Bot, store: Store, realtime: Realtime, s: Suggestion, *, state: str) -> Suggestion | None:
    """Post the public GLITCH Assistant reply. Retries replay the same message
    (client_message_id = suggestion id). If Messaging is down the asker still
    gets the private card."""
    try:
        posted = await bot.post(
            channel_id=s.channel_id,
            reply_to_id=s.message_id,
            client_message_id=s.id,
            body=strip_refs(s.answer_md),
        )
    except BotRejected:
        metrics.bot_posts.labels("rejected").inc()
        return None
    except AuthorityUnavailable:
        metrics.bot_posts.labels("unavailable").inc()
        await realtime.suggestion(s.asker_id, s.channel_id, s.community_id, suggestion_event(s))
        return None
    metrics.bot_posts.labels("replayed" if posted.replayed else "posted").inc()
    return await store.mark_published(s.id, posted.id, state)
