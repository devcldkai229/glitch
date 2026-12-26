"""Operator commands.

search-cli es-init                         create indexes + aliases (idempotent)
search-cli backfill --community <id> [--lexical] [--semantic-only]
search-cli backfill-all [--step plan|lexical|semantic|all] [--workers 8] [--max-minutes N] [--min-free-gb 25]
                                           every community's history; stop and rerun at any time
search-cli backfill-status
search-cli compact-chunks                  drop the second copy of vectors from an older chunk index
search-cli chunk-once                      run one chunker pass now (no debounce)
"""

from __future__ import annotations

import argparse
import asyncio
import contextlib
import json
import logging
import time

from glitch_ai.telemetry import setup_logging
from search.adapters.es.index import CHUNKS_ALIAS, MESSAGES_ALIAS, MESSAGES_INDEX, chunks_body, messages_body
from search.adapters.es.lens import LENS_ALIAS, LENS_INDEX, lens_body
from search.adapters.postgres.backfill import BackfillStore
from search.application.backfill import Backfill, DiskLow, free_bytes_of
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


async def backfill_all(settings: Settings, args: argparse.Namespace) -> dict[str, object]:
    c = await build(settings, pool_size=args.workers + 2)
    b = Backfill(
        store=BackfillStore(c.store.pool),
        index=c.index,
        messages=c.messages,
        community=c.community,
        workers=args.workers,
        free_bytes=free_bytes_of(args.disk_path),
        min_free_bytes=args.min_free_gb * 2**30,
    )
    out: dict[str, object] = {}

    async def watch() -> None:
        deadline = time.monotonic() + args.max_minutes * 60 if args.max_minutes else float("inf")
        while time.monotonic() < deadline:
            await asyncio.sleep(min(30.0, max(0.1, deadline - time.monotonic())))
            p = b.progress
            print(json.dumps({"messages": p.messages, "channels": p.channels, "per_second": round(p.rate)}), flush=True)
        b.stop.set()

    watcher = asyncio.create_task(watch())
    try:
        if args.step in ("plan", "all"):
            out["channels_planned"] = await b.plan(restart=args.replan)
        if args.step in ("lexical", "all") and not b.stop.is_set():
            p = await b.lexical()
            out.update(messages=p.messages, channels=p.channels, per_second=round(p.rate))
        if args.step in ("semantic", "all") and not b.stop.is_set():
            out["semantic_channels_queued"] = await b.feed(debounce_s=settings.chunk_debounce_s)
    except DiskLow as e:
        out["stopped"] = str(e)
    finally:
        watcher.cancel()
        with contextlib.suppress(asyncio.CancelledError):
            await watcher
        out["status"] = (await b.store.status()).__dict__
        await c.aclose()
    return out


async def backfill_status(settings: Settings) -> dict[str, object]:
    c = await build(settings, pool_size=2)
    try:
        return dict((await BackfillStore(c.store.pool).status()).__dict__)
    finally:
        await c.aclose()


async def compact_chunks(settings: Settings) -> dict[str, object]:
    c = await build(settings, pool_size=2)
    try:
        if c.embedder is None:
            return {"moved": 0}
        icu = await c.index.has_icu()
        return await c.index.compact_chunks(chunks_body(settings.es_shards, icu, c.embedder.dimensions))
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
    a = sub.add_parser("backfill-all")
    a.add_argument("--step", choices=("plan", "lexical", "semantic", "all"), default="all")
    a.add_argument("--workers", type=int, default=8)
    a.add_argument("--max-minutes", type=float, default=0, help="stop after this long (0 = until done)")
    a.add_argument("--min-free-gb", type=int, default=25, help="stop when the disk has less than this")
    a.add_argument("--disk-path", default=".", help="a path on the disk Elasticsearch and Postgres write to")
    a.add_argument("--replan", action="store_true", help="visit every community again (new channels, AI consent)")
    sub.add_parser("backfill-status")
    sub.add_parser("compact-chunks")
    sub.add_parser("chunk-once")
    args = p.parse_args()
    settings = Settings.from_env()
    setup_logging("search", "WARNING")
    if args.cmd == "es-init":
        result = asyncio.run(es_init(settings))
    elif args.cmd == "backfill":
        result = asyncio.run(backfill(settings, args.community, lexical=not args.semantic_only))
    elif args.cmd == "backfill-all":
        result = asyncio.run(backfill_all(settings, args))
    elif args.cmd == "backfill-status":
        result = asyncio.run(backfill_status(settings))
    elif args.cmd == "compact-chunks":
        result = asyncio.run(compact_chunks(settings))
    else:
        result = asyncio.run(chunk_once(settings))
    print(json.dumps(result))


if __name__ == "__main__":
    main()
