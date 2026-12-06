"""Ask (API #2, search §6.2): a deterministic RAG pipeline, not an agent loop.

Events, in order: meta → evidence → delta* → done.
- Evidence is sent before the first token, so the UI shows its sources at once.
- No evidence, or retrieval below threshold → ABSTAINED without any model call.
- AI consent missing → DENIED with lexical hits (search still works).
- Model busy, down, or over budget → FAILED with lexical hits. Never invents.
- Citations are filtered while streaming; an answer left without a valid
  citation (or the abstain sentinel) ends as ABSTAINED.
- Client disconnect or /cancel stops the provider stream; the budget is
  committed for what was actually used, and the audit row is always written.
"""

from __future__ import annotations

import contextlib
import hashlib
import json
import logging
import time
import uuid
from collections.abc import AsyncIterator, Sequence
from dataclasses import dataclass
from datetime import UTC, datetime
from typing import Any

import anyio
from redis.asyncio import Redis

from glitch_ai.guard.budget import BudgetExceeded, BudgetGuard, Reservation
from glitch_ai.guard.citations import ABSTAIN_SENTINEL, StreamingCitationFilter, validate_citations
from glitch_ai.guard.evidence import EvidenceItem, pack_evidence
from glitch_ai.providers.errors import ProviderBusy, ProviderError
from glitch_ai.providers.ports import ChatMessage
from glitch_ai.providers.registry import ProviderRegistry
from glitch_ai.telemetry import fingerprint, metrics
from glitch_ai.tokens import estimate_tokens
from search.adapters.es.index import LexicalHit
from search.adapters.postgres.store import AuditRecord, SearchStore
from search.application.acl import Acl
from search.application.retrieval import Evidence, Retriever
from search.domain.highlight import plain_snippet
from search.domain.timeparse import parse_time_range

from . import prompts

log = logging.getLogger("search.ask")

TASK = "search.ask.answer"
EVIDENCE_K = 8
EVIDENCE_TOKENS = 3000
FALLBACK_HITS = 5
ANSWER_CACHE_TTL_S = 600
CANCEL_TTL_S = 300
CANCEL_POLL_S = 0.5
MAX_QUESTION_CHARS = 500

Event = tuple[str, dict[str, Any]]


def uuid7() -> str:
    """Time-ordered UUIDv7 (ids sort by creation, like the Go services)."""
    ms = int(time.time() * 1000)
    rand = uuid.uuid4().int & ((1 << 74) - 1)
    value = (ms << 80) | (0x7 << 76) | ((rand >> 62) << 64) | (0b10 << 62) | (rand & ((1 << 62) - 1))
    return str(uuid.UUID(int=value))


def normalize_question(q: str) -> str:
    return " ".join(q.lower().split())


def cancel_key(ask_id: str) -> str:
    return f"ask:cancel:{ask_id}"


@dataclass(frozen=True)
class AskInput:
    user_id: str
    community_id: str
    question: str
    channel_ids: Sequence[str] | None = None


class InvalidQuestion(ValueError):
    pass


class AskService:
    def __init__(
        self,
        *,
        acl: Acl,
        retriever: Retriever,
        registry: ProviderRegistry,
        store: SearchStore,
        redis: Redis,
        budget: BudgetGuard,
        timezone: str,
    ) -> None:
        self.acl = acl
        self.retriever = retriever
        self.registry = registry
        self.store = store
        self.redis = redis
        self.budget = budget
        self.tz = timezone

    @staticmethod
    def validate(inp: AskInput) -> str:
        q = " ".join(inp.question.split())
        if not q or len(q) > MAX_QUESTION_CHARS:
            raise InvalidQuestion("question must be 1-500 characters")
        return q

    @staticmethod
    def _fallback(hits: Sequence[LexicalHit]) -> list[dict[str, Any]]:
        return [
            {
                "message_id": h.message_id,
                "channel_id": h.channel_id,
                "seq": h.seq,
                "created_at": h.created_at,
                "snippet": plain_snippet(h.body, 200),
            }
            for h in hits[:FALLBACK_HITS]
        ]

    @staticmethod
    def _evidence_items(ev: Sequence[Evidence]) -> tuple[list[EvidenceItem], dict[str, str]]:
        labels: dict[str, str] = {}
        items: list[EvidenceItem] = []
        for e in ev:
            label = labels.setdefault(e.channel_id, f"C{len(labels) + 1}")
            items.append(EvidenceItem(ref=e.ref, text=e.text, channel_label=label, time_label=e.created_at[:16]))
        return items, labels

    def _cache_key(self, q: str, ev: Sequence[Evidence], model: str) -> str:
        h = hashlib.sha256()
        h.update(normalize_question(q).encode())
        for e in ev:
            h.update(b"|" + e.ref.encode() + b":" + hashlib.sha256(e.text.encode()).digest())
        h.update(f"|{prompts.PROMPT_VERSION}|{model}".encode())
        return f"ask:ans:{h.hexdigest()}"

    async def _cancelled(self, ask_id: str) -> bool:
        try:
            return bool(await self.redis.exists(cancel_key(ask_id)))
        except Exception:
            return False

    async def cancel(self, ask_id: str) -> None:
        await self.redis.set(cancel_key(ask_id), "1", ex=CANCEL_TTL_S)

    async def run(self, inp: AskInput, ask_id: str) -> AsyncIterator[Event]:
        q = self.validate(inp)
        started = time.perf_counter()
        audit: dict[str, Any] = {
            "state": "FAILED",
            "reason": None,
            "answer": None,
            "provider": None,
            "model": None,
            "in": 0,
            "out": 0,
            "first_ms": None,
            "cached": False,
            "citations": [],
        }
        reservation: Reservation | None = None
        try:
            readable = await self.acl.readable(inp.user_id, inp.community_id)
            requested = set(inp.channel_ids or [])
            if not readable.ai_enabled:
                channels = sorted(readable.channel_ids & requested if requested else readable.channel_ids)
                yield "meta", {"ask_id": ask_id, "scope_channels": len(channels)}
                hits = await self.retriever.lexical(q, inp.community_id, channels, None, size=FALLBACK_HITS)
                audit.update(state="DENIED", reason="AI_DISABLED")
                yield "done", {"state": "DENIED", "reason": "AI_DISABLED", "fallback_hits": self._fallback(hits)}
                return
            ai_channels = readable.ai_channel_ids
            channels = sorted(ai_channels & requested if requested else ai_channels)
            yield "meta", {"ask_id": ask_id, "scope_channels": len(channels)}

            tr = parse_time_range(q, datetime.now(UTC), self.tz)
            result = await self.retriever.retrieve(
                user_id=inp.user_id,
                community_id=inp.community_id,
                query=q,
                channels=channels,
                time_range=tr,
                k=EVIDENCE_K,
            )
            if not result.evidence:
                metrics.abstain.labels(task=TASK, reason="NO_EVIDENCE").inc()
                audit.update(state="ABSTAINED", reason="NO_EVIDENCE")
                yield (
                    "done",
                    {
                        "state": "ABSTAINED",
                        "reason": "NO_EVIDENCE",
                        "fallback_hits": self._fallback(result.lexical_hits),
                    },
                )
                return

            items, _labels = self._evidence_items(result.evidence)
            packed = pack_evidence(items, max_tokens=EVIDENCE_TOKENS)
            kept = {it.ref for it in packed.items}
            evidence = [e for e in result.evidence if e.ref in kept]
            by_ref = {e.ref: e for e in evidence}
            yield (
                "evidence",
                {
                    "items": [
                        {
                            "id": e.ref,
                            "message_id": e.anchor_message_id,
                            "channel_id": e.channel_id,
                            "seq": e.anchor_seq,
                            "created_at": e.created_at,
                            "snippet": plain_snippet(e.rows[-1].body or "" if e.rows else e.text, 200),
                            "message_ids": list(e.message_ids),
                        }
                        for e in evidence
                    ]
                },
            )

            chat = self.registry.chat(TASK)
            audit.update(provider=chat.provider, model=chat.model_id)
            cache_key = self._cache_key(q, evidence, chat.model_id)
            cached = await self._cache_get(cache_key)
            if cached is not None:
                metrics.cache.labels(cache="answer", outcome="hit").inc()
                audit.update(
                    state="ANSWERED",
                    answer=cached["text"],
                    cached=True,
                    first_ms=0,
                    citations=[
                        (by_ref[r].anchor_message_id, by_ref[r].channel_id) for r in cached["cited"] if r in by_ref
                    ],
                )
                yield "delta", {"text": cached["text"]}
                yield (
                    "done",
                    {
                        "state": "ANSWERED",
                        "cached": True,
                        "citations": self._citations(cached["cited"], by_ref),
                        "usage": {"in": 0, "out": 0},
                    },
                )
                return
            metrics.cache.labels(cache="answer", outcome="miss").inc()

            system = prompts.system_prompt(datetime.now(UTC), self.tz)
            user = prompts.user_prompt(packed.block, q)
            req = chat.request(
                [ChatMessage(role="user", content=user)],
                system=system,
                metadata={"task": TASK, "community_id": inp.community_id, "run_id": ask_id},
            )
            estimate = estimate_tokens(system) + estimate_tokens(user) + req.max_output_tokens
            try:
                reservation = await self.budget.reserve(inp.community_id, estimate)
            except BudgetExceeded:
                audit.update(state="FAILED", reason="BUDGET_EXCEEDED")
                yield (
                    "done",
                    {
                        "state": "FAILED",
                        "reason": "BUDGET_EXCEEDED",
                        "fallback_hits": self._fallback(result.lexical_hits),
                    },
                )
                return

            raw = ""
            held = True
            suppressed = False
            filt = StreamingCitationFilter(kept)
            last_poll = time.monotonic()
            try:
                async for delta in chat.stream(req):
                    if delta.usage is not None:
                        audit.update(**{"in": delta.usage.input_tokens, "out": delta.usage.output_tokens})
                    if not delta.text:
                        continue
                    raw += delta.text
                    if audit["first_ms"] is None:
                        audit["first_ms"] = int((time.perf_counter() - started) * 1000)
                    # Hold output until it cannot be the abstain sentinel.
                    if held:
                        head = raw.lstrip()
                        if len(head) < len(ABSTAIN_SENTINEL) and ABSTAIN_SENTINEL.startswith(head):
                            continue
                        held = False
                        suppressed = head.startswith(ABSTAIN_SENTINEL)
                        out = "" if suppressed else filt.feed(raw)
                    else:
                        out = "" if suppressed else filt.feed(delta.text)
                    if out:
                        yield "delta", {"text": out}
                    if time.monotonic() - last_poll >= CANCEL_POLL_S:
                        last_poll = time.monotonic()
                        if await self._cancelled(ask_id):
                            audit.update(
                                state="CANCELLED", reason="USER_CANCELLED", out=audit["out"] or estimate_tokens(raw)
                            )
                            yield "done", {"state": "CANCELLED"}
                            return
            except ProviderError as e:
                reason = "MODEL_BUSY" if isinstance(e, ProviderBusy) else "MODEL_UNAVAILABLE"
                audit.update(state="FAILED", reason=reason, out=estimate_tokens(raw))
                yield (
                    "done",
                    {"state": "FAILED", "reason": reason, "fallback_hits": self._fallback(result.lexical_hits)},
                )
                return
            if held and raw.strip() and ABSTAIN_SENTINEL not in raw:
                tail = filt.feed(raw) + filt.flush()  # a very short answer never left the hold
            else:
                tail = "" if held or suppressed else filt.flush()
            if tail:
                yield "delta", {"text": tail}

            check = validate_citations(raw, kept)
            if check.dropped:
                metrics.citation_dropped.labels(task=TASK).inc(check.dropped)
            if check.abstain:
                reason = "MODEL_ABSTAINED" if ABSTAIN_SENTINEL in raw else "NO_CITATION"
                metrics.abstain.labels(task=TASK, reason=reason).inc()
                audit.update(state="ABSTAINED", reason=reason, answer=check.text)
                yield (
                    "done",
                    {"state": "ABSTAINED", "reason": reason, "fallback_hits": self._fallback(result.lexical_hits)},
                )
                return
            audit.update(
                state="ANSWERED",
                answer=check.text,
                citations=[(by_ref[r].anchor_message_id, by_ref[r].channel_id) for r in check.cited],
            )
            await self._cache_put(cache_key, check.text, list(check.cited))
            yield (
                "done",
                {
                    "state": "ANSWERED",
                    "citations": self._citations(check.cited, by_ref),
                    "usage": {"in": audit["in"], "out": audit["out"]},
                },
            )
        except BaseException:
            if audit["state"] == "FAILED" and audit["reason"] is None:
                audit.update(state="CANCELLED", reason="DISCONNECTED")
            raise
        finally:
            # Runs on disconnect too: shield so the budget and audit still land.
            with anyio.CancelScope(shield=True):
                await self._finish(inp, q, ask_id, audit, reservation=reservation, started=started)

    @staticmethod
    def _citations(cited: Sequence[str], by_ref: dict[str, Evidence]) -> list[dict[str, Any]]:
        return [
            {
                "ref": r,
                "message_id": by_ref[r].anchor_message_id,
                "channel_id": by_ref[r].channel_id,
                "seq": by_ref[r].anchor_seq,
            }
            for r in cited
            if r in by_ref
        ]

    async def _cache_get(self, key: str) -> dict[str, Any] | None:
        try:
            raw = await self.redis.get(key)
        except Exception:
            return None
        if not raw:
            return None
        value: dict[str, Any] = json.loads(raw)
        return value

    async def _cache_put(self, key: str, text: str, cited: list[str]) -> None:
        with contextlib.suppress(Exception):  # cache write is best effort
            await self.redis.set(key, json.dumps({"text": text, "cited": cited}), ex=ANSWER_CACHE_TTL_S)

    async def _finish(
        self,
        inp: AskInput,
        q: str,
        ask_id: str,
        audit: dict[str, Any],
        *,
        reservation: Reservation | None,
        started: float,
    ) -> None:
        try:
            if reservation is not None:
                used = int(audit["in"]) + int(audit["out"])
                await self.budget.commit(reservation, used)
            await self.store.record_ask(
                AuditRecord(
                    id=ask_id,
                    user_id=inp.user_id,
                    community_id=inp.community_id,
                    question_text=q,
                    question_hash=hashlib.sha256(normalize_question(q).encode()).digest(),
                    state=audit["state"],
                    reason=audit["reason"],
                    answer_text=audit["answer"],
                    provider=audit["provider"],
                    model_id=audit["model"],
                    prompt_version=prompts.PROMPT_VERSION,
                    input_tokens=int(audit["in"]),
                    output_tokens=int(audit["out"]),
                    first_token_ms=audit["first_ms"],
                    total_ms=int((time.perf_counter() - started) * 1000),
                    cached=bool(audit["cached"]),
                    citations=audit["citations"],
                )
            )
            log.info(
                "ask finished",
                extra={
                    "ask_id": ask_id,
                    "state": audit["state"],
                    "reason": audit["reason"],
                    "q_fp": fingerprint(q),
                    "q_len": len(q),
                    "tokens_in": audit["in"],
                    "tokens_out": audit["out"],
                    "first_token_ms": audit["first_ms"],
                },
            )
        except Exception:
            log.exception("ask finalization failed", extra={"ask_id": ask_id})
