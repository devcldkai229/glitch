"""Curator (AI-3 §3.4): turn a resolved question into a Knowledge Card.

Steps: read the question and its conversation from Messaging, extract a card
with the model, validate the source refs in code, keep anything that looks
like a credential a DRAFT, merge into a near-duplicate card instead of adding
a new one, then index it in `glitch-qa-cards`.
"""

from __future__ import annotations

import logging

from glitch_ai.clients.errors import AuthorityUnavailable
from glitch_ai.clients.http import Unavailable
from glitch_ai.clients.messaging import MessageRow
from glitch_ai.ids import uuid7
from qa.adapters.postgres.store import Card, CurationJob, Store
from qa.application.llm import LlmError
from qa.application.ports import Cards, Llm, Messages
from qa.application.prompts import CARD_SYSTEM, card_user
from qa.domain.answer import (
    CARD_DUPLICATE_SCORE,
    CARD_SCHEMA,
    PUBLISH_CONFIDENCE,
    clamp_title,
    contains_secret,
    normalize_tags,
)
from qa.domain.detect import ASSISTANT_USER_ID
from qa.metrics import metrics

log = logging.getLogger("qa.curator")

MAX_ATTEMPTS = 3
CONTEXT_AFTER = 40
MAX_LINES = 30
ALL_STATUSES = ("PUBLISHED", "DRAFT", "NEEDS_REVIEW", "STALE")


class CurationSkipped(Exception):
    def __init__(self, reason: str) -> None:
        super().__init__(reason)
        self.reason = reason


def card_text(title: str, question: str, answer: str) -> str:
    return f"{title}\n{question}\n{answer}"


def conversation(question: MessageRow, after: list[MessageRow], answers: dict[str, MessageRow]) -> list[MessageRow]:
    """The question, its replies and thread, and the messages people marked as
    the answer. Without replies, the next messages give the context."""

    def usable(r: MessageRow) -> bool:
        return (
            r.visible and r.kind == "USER" and r.author_id != ASSISTANT_USER_ID and r.channel_id == question.channel_id
        )

    picked: dict[str, MessageRow] = {question.id: question}
    for r in after:
        if usable(r) and question.id in (r.reply_to_id, r.thread_root_id):
            picked[r.id] = r
    for r in answers.values():
        if usable(r):
            picked[r.id] = r
    if len(picked) == 1:
        for r in after:
            if usable(r):
                picked[r.id] = r
            if len(picked) >= 15:
                break
    return sorted(picked.values(), key=lambda r: r.seq)[:MAX_LINES]


class Curator:
    def __init__(self, *, store: Store, messages: Messages, cards: Cards, llm: Llm) -> None:
        self.store = store
        self.messages = messages
        self.cards = cards
        self.llm = llm

    async def run_once(self) -> int:
        jobs = await self.store.claim_curation(limit=5)
        for j in jobs:
            await self.handle(j)
        return len(jobs)

    async def handle(self, job: CurationJob) -> Card | None:
        try:
            card = await self._curate(job)
        except CurationSkipped as s:
            await self.store.finish_curation(job.message_id, state="DONE", error=s.reason)
            metrics.cards.labels(s.reason).inc()
            return None
        except (LlmError, AuthorityUnavailable, Unavailable) as e:
            reason = "llm" if isinstance(e, LlmError) else "dependency"
            if job.attempts >= MAX_ATTEMPTS:
                await self.store.finish_curation(job.message_id, state="FAILED", error=reason)
                metrics.cards.labels("failed").inc()
            else:
                await self.store.release_curation(job.message_id, reason)
            return None
        except Exception:
            log.exception("curation failed")
            await self.store.finish_curation(job.message_id, state="FAILED", error="error")
            metrics.cards.labels("failed").inc()
            return None
        await self.store.finish_curation(job.message_id, state="DONE", card_id=card.id)
        return card

    async def _curate(self, job: CurationJob) -> Card:
        rows = await self.messages.batch_get([job.message_id, *job.answer_ids])
        question = rows.get(job.message_id)
        if question is None or not question.visible or question.channel_id != job.channel_id:
            raise CurationSkipped("question_gone")
        page = await self.messages.range(job.channel_id, question.seq, limit=CONTEXT_AFTER)
        answers = {a: rows[a] for a in job.answer_ids if a in rows}
        lines = conversation(question, page.items, answers)
        if len(lines) < 2:
            raise CurationSkipped("no_answer")
        refs = {f"M{i}": r for i, r in enumerate(lines, 1)}
        res = await self.llm.json(
            "qa.card.extract",
            system=CARD_SYSTEM,
            user=card_user([(ref, r.body or "", r.id in answers) for ref, r in refs.items()]),
            schema=CARD_SCHEMA,
        )
        p = res.parsed
        cited = []
        for raw in p.get("source_refs") or []:
            ref = str(raw).strip("[] ").upper()
            if ref in refs and refs[ref].id not in cited:
                cited.append(refs[ref].id)
        title = clamp_title(str(p.get("title") or ""))
        question_text = str(p.get("question_canonical") or "").strip()[:600]
        answer_md = str(p.get("answer_steps_md") or "").strip()[:4000]
        # The answer must come from a reply, not only from the question itself.
        if not title or not question_text or not answer_md or not (set(cited) - {question.id}):
            raise CurationSkipped("invalid_card")
        try:
            confidence = max(0.0, min(1.0, float(p.get("confidence") or 0.0)))
        except (TypeError, ValueError):
            confidence = 0.0
        secret = bool(p.get("contains_secrets")) or contains_secret(
            [title, question_text, answer_md, *(r.body or "" for r in lines)]
        )
        status = "PUBLISHED" if confidence >= PUBLISH_CONFIDENCE and not secret else "DRAFT"
        tags = normalize_tags(p.get("tags") or [])
        text = card_text(title, question_text, answer_md)
        vec = await self.llm.embed_document(text)

        merged: Card | None = None
        if vec is not None:
            try:
                hits = await self.cards.search(
                    community_id=job.community_id,
                    channel_ids=[job.channel_id],
                    vector=vec,
                    text=text,
                    k=1,
                    statuses=ALL_STATUSES,
                )
            except Exception:
                metrics.dependency_errors.labels("elasticsearch").inc()
                hits = []
            if hits and hits[0].score >= CARD_DUPLICATE_SCORE:
                merged = await self.store.merge_card(
                    hits[0].card_id,
                    question=question_text,
                    answer_md=answer_md,
                    tags=tags,
                    sources=cited,
                    status=status,
                    confidence=round(confidence, 2),
                )
        card = merged or await self.store.insert_card(
            card_id=uuid7(),
            community_id=job.community_id,
            channel_id=job.channel_id,
            title=title,
            question=question_text,
            answer_md=answer_md,
            tags=tags,
            sources=cited,
            status=status,
            confidence=round(confidence, 2),
            origin="AI",
        )
        metrics.cards.labels("merged" if merged else ("draft_secret" if secret else status.lower())).inc()
        if not secret:
            try:
                await self.cards.upsert(
                    card_id=card.id,
                    community_id=card.community_id,
                    channel_id=card.channel_id,
                    status=card.status,
                    text=card_text(card.title, card.question_canonical, card.answer_md),
                    embedding=vec,
                )
            except Exception:
                metrics.dependency_errors.labels("elasticsearch").inc()
                log.warning("card index failed")
        return card
