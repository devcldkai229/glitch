"""Answer eval: run Quick Ask's generation stage on each case.

Retrieval is fixed here (the case's relevant chunks, any injected ones, and
deterministic distractors), so this measures the prompt, the model, citation
filtering and abstention, not Search. The same SYSTEM prompt, evidence packing
and streaming filter as production are used.

Model cost: the default scope `local` uses profile `lens.ask.local` (Ollama
only, free). `cloud` uses `lens.ask` and needs --allow-cloud; the registry
still refuses paid providers unless AI_ALLOW_PAID_PROVIDERS=true.
"""

from __future__ import annotations

import hashlib
from collections.abc import Sequence
from typing import Any

from glitch_ai.guard.evidence import EvidenceItem, pack_evidence
from glitch_ai.ids import uuid7
from lens.application.ask import _SECRET_ASK, EVIDENCE_TOKENS, SYSTEM, AskService, Prepared
from lens.evals.dataset import Case, Chunk, Dataset

DISTRACTORS = 2


def _rank(case_id: str, chunk_id: str) -> str:
    return hashlib.sha256(f"{case_id}:{chunk_id}".encode()).hexdigest()


def evidence_for(case: Case, corpus: dict[str, Chunk]) -> list[Chunk]:
    """Relevant + injected + distractors, in a fixed per-case shuffled order."""
    chosen = list(dict.fromkeys((*case.relevant, *case.inject)))
    rest = sorted((c for c in corpus if c not in chosen), key=lambda c: _rank(case.id, c))
    chosen += rest[: DISTRACTORS + (1 if not case.relevant else 0)]
    return [corpus[c] for c in sorted(chosen, key=lambda c: _rank(case.id + "/order", c))]


class _NoHistory:
    async def save_ask(self, **_: Any) -> None:
        return None


def prepared(case: Case, chunks: Sequence[Chunk], scope: str) -> Prepared:
    p = Prepared(uuid7(), "eval", "eval", "eval", case.question, status="", model_scope=scope)
    items: list[EvidenceItem] = []
    for i, ch in enumerate(chunks, start=1):
        ref = f"E{i}"
        p.evidence.append(
            {"ref": ref, "kind": ch.source, "artifact_id": ch.id, "title": ch.path or ch.title, "anchor": ch.anchor}
        )
        p.texts[ref] = ch.text
        items.append(EvidenceItem(ref=ref, text=ch.text, channel_label=ch.source))
    packed = pack_evidence(items, max_tokens=EVIDENCE_TOKENS)
    p.system = SYSTEM
    p.user = f"{packed.block}\n\nQuestion: {case.question}"
    return p


async def run_case(ask: AskService, case: Case, data: Dataset, scope: str) -> dict[str, Any]:
    if _SECRET_ASK.search(case.question):  # same gate as prepare(): no model call
        return {"id": case.id, "status": "REFUSED", "answer_md": "", "cited": []}
    p = prepared(case, evidence_for(case, data.corpus), scope)
    done: dict[str, Any] = {}
    error = None
    async for event, body in ask.stream(p):
        if event == "done":
            done = body
        elif event == "error":
            error = body.get("error")
    return {
        "id": case.id,
        "status": "FAILED" if error else done.get("status"),
        "answer_md": done.get("answer_md", ""),
        "cited": [e["artifact_id"] for e in done.get("evidence", []) if done.get("status") == "ANSWERED"],
        "error": error,
    }


def ask_service(registry: Any) -> AskService:
    """Only stream() is used: no Lens service, Search or budget (no reservation)."""
    return AskService(service=None, store=_NoHistory(), search=None, registry=registry, budget=None)  # type: ignore[arg-type]
