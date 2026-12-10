"""GL-ADR-067 ship gate: hybrid Lens retrieval (BM25 + bge-m3 kNN, RRF) on the
Lens eval set, with a real local Ollama. Skipped when Ollama or bge-m3 is not
reachable (CI has no model); the lexical baseline test always runs.

Gate from the ADR: cross-language hit@5 >= 0.67 and no lexical floor lowered.
"""

from __future__ import annotations

import json
import os

import httpx
import pytest
from elasticsearch import AsyncElasticsearch

from glitch_ai.providers.ollama import OllamaClient, OllamaEmbedding
from search.evals.lens_retrieval import EMBED_DIMS, EMBED_MODEL, rank

from .test_lens_eval_baseline import DATASET, _hit_rate

OLLAMA = os.environ.get("LENS_EVAL_OLLAMA_URL", "http://127.0.0.1:11434")


def _ollama_has_model() -> bool:
    try:
        tags = httpx.get(f"{OLLAMA}/api/tags", timeout=2.0).json()
    except Exception:
        return False
    return any(str(m.get("name", "")).split(":")[0] == EMBED_MODEL for m in tags.get("models", []))


@pytest.mark.skipif(not _ollama_has_model(), reason=f"local Ollama with {EMBED_MODEL} not reachable")
async def test_lens_retrieval_hybrid_gate(es: AsyncElasticsearch) -> None:
    dataset = json.loads(DATASET.read_text(encoding="utf-8"))
    client = OllamaClient(OLLAMA)
    try:
        embedder = OllamaEmbedding(client, EMBED_MODEL, EMBED_DIMS, timeout_s=120.0)
        ranked, mode = await rank(es, dataset, embedder=embedder)
    finally:
        await client.aclose()
    assert mode == "hybrid"
    hit5 = _hit_rate(dataset["cases"], ranked, 5)
    by_tag = {t: _hit_rate(dataset["cases"], ranked, 5, t) for t in ("lexical", "paraphrase", "cross-language")}
    print(f"lens retrieval hybrid: hit@5={hit5:.2f} " + " ".join(f"{t}={v:.2f}" for t, v in by_tag.items()))
    # Measured 2026-12-10 (bge-m3 via Ollama, lens-eval-v1, 27 cases): 1.00 overall
    # and in every tag (BM25 alone: 0.76, cross-language 0.33). Floors leave room
    # for one or two cases to move with a model update; the ADR gate is 0.67.
    assert by_tag["cross-language"] >= 0.67
    assert hit5 >= 0.90
    assert by_tag["lexical"] >= 0.90
    assert by_tag["paraphrase"] >= 0.85
    assert await es.indices.get(index="glitch-lens-eval-*", allow_no_indices=True) == {}
