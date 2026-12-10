"""Rank the Lens eval corpus with Search's real Lens retrieval (Q1).

python -m search.evals.lens_retrieval --dataset ../lens/evals/lens-eval-v1.json --out ranked.json

The corpus goes into a throwaway index (`glitch-lens-eval-<random>`, its own
alias) with the production mapping, each case is queried through
`LensIndex.search` exactly as Quick Ask does, and the index is deleted at the
end. The live `glitch-lens-chunks` alias is never touched, and only a local
Elasticsearch is accepted. Score the output with
`python -m lens.evals retrieval --dataset … --ranked ranked.json` (the
dataset and its scorer belong to Lens; this side only ranks).
"""

from __future__ import annotations

import argparse
import asyncio
import json
import secrets
import sys
from pathlib import Path
from typing import Any
from urllib.parse import urlparse

from elasticsearch import AsyncElasticsearch

from search.adapters.es.index import EsIndex
from search.adapters.es.lens import LensChunkDoc, LensIndex, lens_body

COMMUNITY = "00000000-0000-7000-8000-00000000e001"
CHANNEL = "00000000-0000-7000-8000-00000000e0c1"
LOCAL_HOSTS = frozenset({"localhost", "127.0.0.1", "::1", "host.docker.internal"})
RETRIEVAL = "lexical"  # what LensIndex.search does today (BM25); hybrid is GL-ADR proposal, not built


def docs(dataset: dict[str, Any]) -> list[LensChunkDoc]:
    """Every chunk is its own artifact, so a hit's artifact_id is the chunk id."""
    return [
        LensChunkDoc(
            artifact_id=c["id"],
            artifact_version=1,
            ordinal=0,
            source_id=f"src-{c['source'].lower()}-{c['title']}",
            source=c["source"],
            community_id=COMMUNITY,
            channel_id=CHANNEL,
            sensitivity="PRIVATE",
            anchor=c["anchor"],
            path=c.get("path") or "",
            commit=None,
            title=c["title"],
            text=c["text"],
        )
        for c in dataset["corpus"]
    ]


async def rank(es: AsyncElasticsearch, dataset: dict[str, Any], *, size: int = 10) -> dict[str, list[str]]:
    """{case_id: [chunk ids, best first]} for every case that has relevant chunks."""
    name = f"glitch-lens-eval-{secrets.token_hex(4)}"
    index = EsIndex(es)
    await index.ensure_index(name, f"{name}-alias", lens_body(1, await index.has_icu()))
    try:
        lens = LensIndex(es, alias=f"{name}-alias")
        await lens.upsert(docs(dataset))
        await es.indices.refresh(index=name)
        out: dict[str, list[str]] = {}
        for case in dataset["cases"]:
            if not case.get("relevant"):
                continue
            hits = await lens.search(
                case["question"],
                community_id=COMMUNITY,
                channel_id=CHANNEL,
                source_ids=None,
                sensitivities=["PUBLIC", "PRIVATE"],
                size=size,
            )
            out[case["id"]] = [h.artifact_id for h in hits]
        return out
    finally:
        await es.indices.delete(index=name, ignore_unavailable=True)


def _local(url: str) -> bool:
    return (urlparse(url).hostname or "").lower() in LOCAL_HOSTS


async def _main(args: argparse.Namespace) -> int:
    if not _local(args.es):
        print(f"refusing a non-local Elasticsearch: {urlparse(args.es).hostname}", file=sys.stderr)
        return 2
    dataset = json.loads(await asyncio.to_thread(Path(args.dataset).read_text, encoding="utf-8"))
    es = AsyncElasticsearch(args.es, request_timeout=30)
    try:
        ranked = await rank(es, dataset, size=args.size)
    finally:
        await es.close()
    body = json.dumps({"dataset": dataset.get("version"), "retrieval": RETRIEVAL, "ranked": ranked}, indent=1)
    if args.out:
        await asyncio.to_thread(Path(args.out).write_text, body + "\n", encoding="utf-8")
    else:
        print(body)
    return 0


def main(argv: list[str] | None = None) -> int:
    ap = argparse.ArgumentParser(prog="python -m search.evals.lens_retrieval")
    ap.add_argument("--dataset", required=True)
    ap.add_argument("--es", default="http://127.0.0.1:9200", help="local Elasticsearch only")
    ap.add_argument("--size", type=int, default=10)
    ap.add_argument("--out")
    return asyncio.run(_main(ap.parse_args(argv)))


if __name__ == "__main__":
    raise SystemExit(main())
