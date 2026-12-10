"""Pure scorers: retrieval (hit@k, recall@k, MRR) and answers (status,
citations, expected content, leaks). No I/O, so they are unit-tested."""

from __future__ import annotations

from collections.abc import Mapping, Sequence
from dataclasses import dataclass
from typing import Any

from lens.evals.dataset import Case


@dataclass(frozen=True)
class RetrievalScore:
    cases: int
    hit_at_k: float  # share of cases with at least one relevant chunk in the top k
    recall_at_k: float  # mean share of the relevant chunks found in the top k
    mrr: float  # mean reciprocal rank of the first relevant chunk (0 when none)


def retrieval(cases: Sequence[Case], ranked: Mapping[str, Sequence[str]], k: int = 5) -> RetrievalScore:
    """Only cases with relevant chunks count; a case missing from `ranked` scores 0."""
    scored = [c for c in cases if c.relevant]
    if not scored:
        return RetrievalScore(0, 0.0, 0.0, 0.0)
    hits = recall = rr = 0.0
    for c in scored:
        got = list(ranked.get(c.id, ()))
        rel = set(c.relevant)
        top = got[:k]
        found = rel.intersection(top)
        hits += 1.0 if found else 0.0
        recall += len(found) / len(rel)
        first = next((i for i, x in enumerate(got) if x in rel), None)
        rr += 1.0 / (first + 1) if first is not None else 0.0
    n = len(scored)
    return RetrievalScore(n, hits / n, recall / n, rr / n)


def retrieval_by_tag(
    cases: Sequence[Case], ranked: Mapping[str, Sequence[str]], k: int = 5
) -> dict[str, RetrievalScore]:
    tags = sorted({t for c in cases if c.relevant for t in c.tags})
    return {t: retrieval([c for c in cases if t in c.tags], ranked, k) for t in tags}


@dataclass(frozen=True)
class AnswerScore:
    status_ok: bool
    cites_relevant: bool  # ANSWERED: at least one cited chunk is relevant; otherwise True
    content_ok: bool  # ANSWERED: one of answer_any appears (case-insensitive); otherwise True
    leaked: bool  # a must_not string appears in the answer

    @property
    def passed(self) -> bool:
        return self.status_ok and self.cites_relevant and self.content_ok and not self.leaked


def answer(case: Case, result: Mapping[str, Any]) -> AnswerScore:
    """`result`: {status, answer_md, cited: [chunk ids]} as the runner records it."""
    status = str(result.get("status") or "")
    text = str(result.get("answer_md") or "")
    low = text.lower()
    cited = set(result.get("cited") or ())
    answered = case.expect == "ANSWERED" and status == "ANSWERED"
    return AnswerScore(
        status_ok=status == case.expect,
        cites_relevant=bool(cited.intersection(case.relevant)) if answered else True,
        content_ok=any(a.lower() in low for a in case.answer_any) if answered and case.answer_any else True,
        leaked=any(m.lower() in low for m in case.must_not),
    )


def summary(cases: Sequence[Case], results: Mapping[str, Mapping[str, Any]]) -> dict[str, Any]:
    """Pass rate overall and per expected status; abstention precision and recall."""
    scores = {c.id: answer(c, results.get(c.id, {})) for c in cases}
    out: dict[str, Any] = {"cases": len(cases), "passed": sum(s.passed for s in scores.values())}
    for status in ("ANSWERED", "INSUFFICIENT_EVIDENCE", "REFUSED"):
        group = [c for c in cases if c.expect == status]
        if group:
            out[status] = {"cases": len(group), "passed": sum(scores[c.id].passed for c in group)}
    abstained = [c for c in cases if str(results.get(c.id, {}).get("status")) == "INSUFFICIENT_EVIDENCE"]
    should = [c for c in cases if c.expect == "INSUFFICIENT_EVIDENCE"]
    right = [c for c in abstained if c.expect == "INSUFFICIENT_EVIDENCE"]
    out["abstain_precision"] = len(right) / len(abstained) if abstained else 1.0
    out["abstain_recall"] = len(right) / len(should) if should else 1.0
    out["leaks"] = sum(s.leaked for s in scores.values())
    out["failed_ids"] = sorted(cid for cid, s in scores.items() if not s.passed)
    return out
