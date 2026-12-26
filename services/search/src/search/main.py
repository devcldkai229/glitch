"""Process entrypoints: api (uvicorn), indexer (SQS consumer), chunker (worker),
lens-indexer (SQS consumer of `lens.*`, AI-9)."""

from __future__ import annotations

import asyncio
import contextlib
import logging
import os
import signal
from collections.abc import Sequence

import uvicorn
from fastapi import FastAPI

from glitch_ai.events.sqs import Received, SqsConfig, SqsConsumer
from glitch_ai.telemetry import setup_logging
from glitch_ai.tracing import setup_tracing, shutdown_tracing
from search import metrics
from search.adapters.es.lens import LensIndex
from search.adapters.http.app import create_app
from search.application.lens_indexer import LensIndexer
from search.config import Settings
from search.container import build

log = logging.getLogger("search")


def _stop_event() -> asyncio.Event:
    stop = asyncio.Event()
    loop = asyncio.get_running_loop()
    for sig in (signal.SIGINT, signal.SIGTERM):
        with contextlib.suppress(NotImplementedError, RuntimeError):
            loop.add_signal_handler(sig, stop.set)
    return stop


def run_api() -> None:
    settings = Settings.from_env()
    setup_logging("search", settings.log_level)
    setup_tracing("search", "api")
    metrics.serve(settings.metrics_port)
    app = create_app(lambda: build(settings))
    try:
        _serve(app, settings.port)
    finally:
        shutdown_tracing()


def _serve(app: FastAPI, port: int) -> None:
    uvicorn.run(
        app,
        # HTTP_BIND=127.0.0.1 on a dev host (Docker Desktop's host.docker.internal still reaches it);
        # unset = all interfaces, for a container.
        host=os.environ.get("HTTP_BIND") or "0.0.0.0",  # noqa: S104
        port=port,
        log_config=None,
        access_log=False,
        proxy_headers=False,
        timeout_keep_alive=30,
    )


async def _indexer() -> None:
    settings = Settings.from_env()
    setup_logging("search", settings.log_level, unit="indexer")
    setup_tracing("search", "indexer")
    metrics.serve(settings.indexer_metrics_port)
    c = await build(settings, pool_size=4)
    indexer = c.indexer()

    async def handle(batch: Sequence[Received]) -> set[str]:
        done = await indexer.handle(batch)
        metrics.index_events.labels(outcome="ok").inc(len(done))
        metrics.index_events.labels(outcome="failed").inc(len(batch) - len(done))
        return done

    consumer = SqsConsumer(
        SqsConfig(
            queue_url=settings.sqs_queue_url,
            endpoint=settings.sqs_endpoint,
            region=settings.sqs_region,
            access_key_id=settings.sqs_access_key_id,
            secret_access_key=settings.sqs_secret_access_key,
        ),
        handle,
    )
    stop = _stop_event()
    task = asyncio.create_task(consumer.run())
    log.info("indexer started")
    try:
        await stop.wait()
    except asyncio.CancelledError:
        pass
    finally:
        consumer.stop()
        task.cancel()
        with contextlib.suppress(asyncio.CancelledError):
            await task
        await c.aclose()
        shutdown_tracing()


async def _chunker() -> None:
    settings = Settings.from_env()
    setup_logging("search", settings.log_level, unit="chunker")
    setup_tracing("search", "chunker")
    metrics.serve(settings.chunker_metrics_port)
    c = await build(settings, pool_size=4)
    stop = _stop_event()
    chunker = c.chunker()
    log.info("chunker started", extra={"index": c.chunks_index, "semantic": c.embedder is not None})

    async def retention() -> None:
        while not stop.is_set():
            try:
                log.info("retention sweep", extra=await c.store.retention_sweep())
            except Exception:
                log.exception("retention sweep failed")
            with contextlib.suppress(TimeoutError):
                await asyncio.wait_for(stop.wait(), timeout=3600)

    async def backlog() -> None:
        while not stop.is_set():
            try:
                n, age = await c.store.dirty_backlog()
                metrics.dirty_channels.set(n)
                metrics.dirty_oldest.set(age)
            except Exception:
                log.warning("backlog probe failed", exc_info=True)
            with contextlib.suppress(TimeoutError):
                await asyncio.wait_for(stop.wait(), timeout=30)

    try:
        await asyncio.gather(chunker.run_forever(settings.chunk_poll_s, stop), retention(), backlog())
    finally:
        await c.aclose()
        shutdown_tracing()


LENS_BACKFILL_IDLE_S = 60.0


async def _lens_backfill(indexer: LensIndexer, index: LensIndex, stop: asyncio.Event) -> None:
    """GL-ADR-067: embed Lens chunks that were indexed without a vector (embedder
    down at index time, or a new model). Full batches run back to back; an empty
    or failed batch waits a minute. Missing count goes to a gauge for the alert."""
    while not stop.is_set():
        done = 0
        try:
            done = await indexer.backfill()
            metrics.lens_vectors_missing.set(await index.count_missing())
        except Exception as e:
            log.warning("lens vector backfill failed", extra={"error": type(e).__name__})
        if done == 0:
            with contextlib.suppress(TimeoutError):
                await asyncio.wait_for(stop.wait(), LENS_BACKFILL_IDLE_S)


async def _lens_indexer() -> None:
    settings = Settings.from_env()
    setup_logging("search", settings.log_level, unit="lens-indexer")
    setup_tracing("search", "lens-indexer")
    metrics.serve(settings.lens_indexer_metrics_port)
    if not settings.sqs_lens_queue_url or not settings.lens_internal_key:
        log.warning("SQS_LENS_QUEUE_URL or LENS_INTERNAL_API_KEY unset: lens indexer idle")
    c = await build(settings, pool_size=2)
    stop = _stop_event()
    if not settings.sqs_lens_queue_url or not settings.lens_internal_key:
        try:
            await stop.wait()
        finally:
            await c.aclose()
            shutdown_tracing()
        return
    vectors = True
    try:
        await c.lens_index.ensure_vector_field()
    except Exception as e:
        # Strict mapping: writing a vector into an unknown field would fail every event.
        log.warning("lens vector field unavailable; BM25 only", extra={"error": type(e).__name__})
        vectors = False
    lens_indexer, client = c.lens_indexer(vectors=vectors)

    async def handle(batch: Sequence[Received]) -> set[str]:
        done = await lens_indexer.handle(batch)
        metrics.lens_events.labels(outcome="ok").inc(len(done))
        metrics.lens_events.labels(outcome="failed").inc(len(batch) - len(done))
        return done

    consumer = SqsConsumer(
        SqsConfig(
            queue_url=settings.sqs_lens_queue_url,
            endpoint=settings.sqs_endpoint,
            region=settings.sqs_region,
            access_key_id=settings.sqs_access_key_id,
            secret_access_key=settings.sqs_secret_access_key,
        ),
        handle,
    )
    task = asyncio.create_task(consumer.run())
    backfill = asyncio.create_task(_lens_backfill(lens_indexer, c.lens_index, stop))
    log.info("lens indexer started", extra={"vectors": vectors and c.embedder is not None})
    try:
        await stop.wait()
    except asyncio.CancelledError:
        pass
    finally:
        consumer.stop()
        task.cancel()
        backfill.cancel()
        with contextlib.suppress(asyncio.CancelledError):
            await task
        with contextlib.suppress(asyncio.CancelledError):
            await backfill
        await client.aclose()
        await c.aclose()
        shutdown_tracing()


def run_lens_indexer() -> None:
    asyncio.run(_lens_indexer())


def run_indexer() -> None:
    asyncio.run(_indexer())


def run_chunker() -> None:
    asyncio.run(_chunker())
