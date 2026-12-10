"""Q1 baseline: Search's current Lens retrieval (BM25) on the Lens eval set.

The floors are today's measured numbers rounded down. A retrieval change
(hybrid, analyzers) must not fall below them; raise them when it improves.
The full report: python -m lens.evals retrieval --ranked <out of lens_retrieval>.
"""

from __future__ import annotations

import json
from pathlib import Path

from elasticsearch import AsyncElasticsearch

from search.evals.lens_retrieval import rank

DATASET = Path(__file__).resolve().parents[3] / "lens" / "evals" / "lens-eval-v1.json"


def _hit_rate(cases: list[dict], ranked: dict[str, list[str]], k: int, tag: str | None = None) -> float:
    scored = [c for c in cases if c.get("relevant") and (tag is None or tag in c.get("tags", []))]
    hits = sum(1 for c in scored if set(c["relevant"]) & set(ranked.get(c["id"], [])[:k]))
    return hits / len(scored)


async def test_lens_retrieval_baseline(es: AsyncElasticsearch) -> None:
    dataset = json.loads(DATASET.read_text(encoding="utf-8"))
    ranked, mode = await rank(es, dataset)
    assert mode == "lexical"
    answerable = [c for c in dataset["cases"] if c.get("relevant")]
    assert set(ranked) == {c["id"] for c in answerable}
    hit5 = _hit_rate(dataset["cases"], ranked, 5)
    by_tag = {t: _hit_rate(dataset["cases"], ranked, 5, t) for t in ("lexical", "paraphrase", "cross-language")}
    print(f"lens retrieval baseline: hit@5={hit5:.2f} " + " ".join(f"{t}={v:.2f}" for t, v in by_tag.items()))
    # Measured 2026-12-10 (BM25, lens-eval-v1): 0.76 overall, lexical 0.83,
    # paraphrase 0.71, cross-language 0.33.
    assert hit5 >= 0.75
    assert by_tag["lexical"] >= 0.80
    assert by_tag["paraphrase"] >= 0.70
    assert by_tag["cross-language"] >= 0.33
    assert await es.indices.get(index="glitch-lens-eval-*", allow_no_indices=True) == {}  # throwaway index gone
