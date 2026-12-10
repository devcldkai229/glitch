"""Operator commands.

search-cli es-init                         create indexes + aliases (idempotent)
search-cli backfill --community <id> [--lexical] [--semantic-only]
search-cli chunk-once                      run one chunker pass now (no debounce)
"""

from __future__ import annotations

import argparse
import asyncio
import json
import logging

from glitch_ai.telemetry import setup_logging
from search.adapters.es.index import CHUNKS_ALIAS, MESSAGES_ALIAS, MESSAGES_INDEX, chunks_body, messages_body
from search.adapters.es.lens import LENS_ALIAS, LENS_INDEX, lens_body
from search.application.chunker import schedule_backfill
from search.config import Settings
from search.container import build

log = logging.getLogger("search.cli")


async def es_init(settings: Settings) -> dict[str, object]:
    c = await build(settings, pool_size=2)
    try:
        icu = await c.index.has_icu()
        created_messages = await c.index.ensure_index(
            MESSAGES_INDEX, MESSAGES_ALIAS, messages_body(settings.es_shards, icu)
        )
        out: dict[str, object] = {"icu": icu, "messages_created": created_messages}
        out["lens_created"] = await c.index.ensure_index(LENS_INDEX, LENS_ALIAS, lens_body(settings.es_shards, icu))
        if c.lens_index.vector_field is not None:
            out["lens_vector_field"] = c.lens_index.vector_field
            out["lens_vector_added"] = await c.lens_index.ensure_vector_field()
        if c.embedder is not None:
            created = await c.index.ensure_index(
                c.chunks_index, CHUNKS_ALIAS, chunks_body(settings.es_shards, icu, c.embedder.dimensions)
            )
            await c.store.register_index(
                c.chunks_index, CHUNKS_ALIAS, f"{c.embedder.provider}:{c.embedder.model_id}", c.embedder.dimensions
            )
            out.update(chunks_index=c.chunks_index, chunks_created=created)
        await c.store.register_index(MESSAGES_INDEX, MESSAGES_ALIAS, None, None)
        await c.store.register_index(LENS_INDEX, LENS_ALIAS, None, None)
        return out
    finally:
        await c.aclose()


async def backfill(settings: Settings, community_id: str, lexical: bool) -> dict[str, object]:
    c = await build(settings, pool_size=2)
    try:
        n = await schedule_backfill(c.store, c.community, community_id, lexical=lexical)
        return {"channels_marked": n, "lexical": lexical}
    finally:
        await c.aclose()


async def chunk_once(settings: Settings) -> dict[str, object]:
    c = await build(settings, pool_size=2)
    try:
        stats = await c.chunker().run_once(debounce_s=0)
        return dict(stats.__dict__)
    finally:
        await c.aclose()


def main() -> None:
    p = argparse.ArgumentParser(prog="search-cli")
    sub = p.add_subparsers(dest="cmd", required=True)
    sub.add_parser("es-init")
    b = sub.add_parser("backfill")
    b.add_argument("--community", required=True)
    b.add_argument("--semantic-only", action="store_true", help="only (re)build AI windows, keep the message index")
    sub.add_parser("chunk-once")
    args = p.parse_args()
    settings = Settings.from_env()
    setup_logging("search", "WARNING")
    if args.cmd == "es-init":
        result = asyncio.run(es_init(settings))
    elif args.cmd == "backfill":
        result = asyncio.run(backfill(settings, args.community, lexical=not args.semantic_only))
    else:
        result = asyncio.run(chunk_once(settings))
    print(json.dumps(result))


if __name__ == "__main__":
    main()
