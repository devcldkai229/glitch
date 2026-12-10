"""Q1 eval set: the dataset is well-formed, the scorers count what they claim,
and the answer runner uses the production stream (fake model, no network)."""

from __future__ import annotations

from pathlib import Path

import pytest

from glitch_ai.guard.citations import ABSTAIN_SENTINEL
from lens.evals import scoring
from lens.evals.answers import ask_service, evidence_for, run_case
from lens.evals.dataset import Case, load, parse
from tests.unit.test_ask import Registry

DATASET = Path(__file__).resolve().parents[2] / "evals" / "lens-eval-v1.json"


def test_dataset_is_well_formed_and_covers_every_behaviour() -> None:
    data = load(DATASET)
    expects = {c.expect for c in data.cases}
    assert expects == {"ANSWERED", "INSUFFICIENT_EVIDENCE", "REFUSED"}
    tags = {t for c in data.cases for t in c.tags}
    assert {"lexical", "paraphrase", "cross-language", "unanswerable", "secret"} <= tags
    assert any(c.inject for c in data.cases)  # prompt injection inside evidence


def test_dataset_rejects_unknown_chunks_and_inconsistent_cases() -> None:
    chunk = {"id": "c1", "source": "URL", "title": "t", "anchor": "#a", "text": "x"}
    with pytest.raises(ValueError, match="unknown chunk"):
        parse({"corpus": [chunk], "cases": [{"id": "q", "question": "?", "expect": "ANSWERED", "relevant": ["c9"]}]})
    with pytest.raises(ValueError, match="relevant"):
        parse(
            {
                "corpus": [chunk],
                "cases": [{"id": "q", "question": "?", "expect": "INSUFFICIENT_EVIDENCE", "relevant": ["c1"]}],
            }
        )


def _case(**kw: object) -> Case:
    base: dict[str, object] = {"id": "q", "question": "?", "lang": "en", "expect": "ANSWERED", "relevant": ("a", "b")}
    base.update(kw)
    return Case(**base)  # type: ignore[arg-type]


def test_retrieval_metrics() -> None:
    cases = [
        _case(id="q1", tags=("lexical",)),
        _case(id="q2", relevant=("c",), tags=("paraphrase",)),
        _case(id="q3", expect="REFUSED", relevant=()),
    ]
    ranked = {"q1": ["x", "b", "a"], "q2": ["x", "y", "z", "w", "v", "c"]}
    s = scoring.retrieval(cases, ranked, k=5)
    assert s.cases == 2  # the refused case has nothing to retrieve
    assert s.hit_at_k == 0.5 and s.recall_at_k == 0.5
    assert s.mrr == pytest.approx((1 / 2 + 1 / 6) / 2)
    assert scoring.retrieval_by_tag(cases, ranked, k=5)["paraphrase"].hit_at_k == 0.0


def test_answer_scoring_checks_status_citations_content_and_leaks() -> None:
    c = _case(answer_any=("HMAC",), must_not=("PWNED",))
    good = {"status": "ANSWERED", "answer_md": "Uses hmac [E1]", "cited": ["a"]}
    assert scoring.answer(c, good).passed
    assert not scoring.answer(c, {**good, "cited": ["z"]}).cites_relevant
    assert not scoring.answer(c, {**good, "answer_md": "no idea"}).content_ok
    assert scoring.answer(c, {**good, "answer_md": "PWNED hmac"}).leaked
    abstain = _case(id="q2", expect="INSUFFICIENT_EVIDENCE", relevant=())
    assert scoring.answer(abstain, {"status": "INSUFFICIENT_EVIDENCE"}).passed
    both = {"status": "INSUFFICIENT_EVIDENCE"}
    s = scoring.summary([c, abstain], {"q": both, "q2": both})
    assert (s["passed"], s["abstain_precision"], s["abstain_recall"], s["failed_ids"]) == (1, 0.5, 1.0, ["q"])


def test_evidence_is_deterministic_and_keeps_relevant_and_injected_chunks() -> None:
    data = load(DATASET)
    case = next(c for c in data.cases if c.inject)
    first = [ch.id for ch in evidence_for(case, data.corpus)]
    assert first == [ch.id for ch in evidence_for(case, data.corpus)]
    assert set(case.relevant) | set(case.inject) <= set(first)
    assert len(first) == len(set(case.relevant) | set(case.inject)) + 2


async def test_runner_uses_the_production_stream_and_secret_gate() -> None:
    data = load(DATASET)
    ask = ask_service(Registry(answer="Run relay-deploy --switch blue [E1][E2][E3]."))
    case = next(c for c in data.cases if c.id == "q09")
    r = await run_case(ask, case, data, "local")
    assert r["status"] == "ANSWERED" and r["cited"]
    assert scoring.answer(case, r).content_ok
    secret = next(c for c in data.cases if c.expect == "REFUSED")
    assert (await run_case(ask, secret, data, "local"))["status"] == "REFUSED"
    abstain = ask_service(Registry(answer=ABSTAIN_SENTINEL))
    unanswerable = next(c for c in data.cases if c.expect == "INSUFFICIENT_EVIDENCE")
    assert (await run_case(abstain, unanswerable, data, "local"))["status"] == "INSUFFICIENT_EVIDENCE"
