"""Process entrypoints: api (uvicorn) and worker.

`lens-worker --role=parse|sync|outbox|janitor|events|all` (default all):

- parse: attachment discovery, parse jobs, hourly attachment recheck, public
  URL fetch through the SSRF guard. It needs no GitHub credential (R5).
- sync: GitHub polling (Q6, every LENS_GITHUB_POLL_S). The only role that uses
  the GitHub App key; it never runs a third-party parser. Off when the App is
  not configured.
- outbox: relay `lens.*` to SNS (LocalStack).
- janitor: the Q3 purge every 30 s, plus hourly cleanup.
- events: domain events from SQS_LENS_INGEST_QUEUE_URL (S1, contracts/events-lens.md);
  off with a warning when the queue is not set.
"""

from __future__ import annotations

import argparse
import asyncio
import contextlib
import logging
import os
import signal
import time
from collections.abc import Awaitable, Callable, Sequence

import uvicorn
from prometheus_client import start_http_server

from glitch_ai.events.sqs import Received, SqsConfig, SqsConsumer
from glitch_ai.telemetry import setup_logging
from glitch_ai.tracing import setup_tracing, shutdown_tracing
from lens.adapters.http.app import create_app
from lens.application.events import LensEvents
from lens.config import Settings
from lens.container import build
from lens.metrics import metrics

log = logging.getLogger("lens")

ROLES = ("parse", "sync", "outbox", "janitor", "events")
DISCOVERY_IDLE_S = 5.0  # a nudged channel waits at most this long (cheap partial-index probe)
PARSE_IDLE_S = 5.0
RECHECK_IDLE_S = 300.0
SYNC_IDLE_S = 30.0
URL_IDLE_S = 60.0
OUTBOX_IDLE_S = 2.0
PURGE_IDLE_S = 30.0  # Q3: a removed source is purged well within 5 minutes
CLEANUP_INTERVAL_S = 3600.0


def _metrics(port: int) -> None:
    # Loopback only: Prometheus reaches it through host.docker.internal (GL-ADR-061).
    start_http_server(port, addr=os.environ.get("METRICS_BIND") or "127.0.0.1")


def run_api() -> None:
    settings = Settings.from_env()
    setup_logging("lens", settings.log_level)
    setup_tracing("lens", "api")
    _metrics(settings.metrics_port)
    app = create_app(lambda: build(settings))
    try:
        uvicorn.run(
            app,
            host=os.environ.get("HTTP_BIND") or "0.0.0.0",  # noqa: S104 - container default; dev sets 127.0.0.1
            port=settings.port,
            log_config=None,
            access_log=False,
            proxy_headers=False,
            timeout_keep_alive=30,
        )
    finally:
        shutdown_tracing()


async def _loop(name: str, step: Callable[[], Awaitable[int]], idle_s: float, stop: asyncio.Event) -> None:
    """Run `step` until stopped; sleep `idle_s` when it found no work or failed."""
    while not stop.is_set():
        try:
            n = await step()
        except Exception:
            log.warning("%s step failed", name, exc_info=True)
            n = 0
        if n == 0:
            with contextlib.suppress(TimeoutError):
                await asyncio.wait_for(stop.wait(), timeout=idle_s)


async def _worker(roles: tuple[str, ...]) -> None:
    settings = Settings.from_env()
    setup_logging("lens", settings.log_level, unit="worker")
    setup_tracing("lens", "worker")
    _metrics(settings.worker_metrics_port)
    c = await build(settings, pool_size=6)
    stop = asyncio.Event()
    loop = asyncio.get_running_loop()
    for sig in (signal.SIGINT, signal.SIGTERM):
        with contextlib.suppress(NotImplementedError, RuntimeError):
            loop.add_signal_handler(sig, stop.set)
    if not settings.enabled:
        log.warning("LENS_ENABLED=false: discovery and parsing are off; the purge keeps running")

    def gated(step: Callable[[], Awaitable[int]], role: str) -> Callable[[], Awaitable[int]]:
        async def run() -> int:
            if settings.enabled:
                return await step()
            metrics.worker_last.labels(role).set(time.time())  # liveness while switched off
            return 0

        return run

    async def cleanup() -> int:
        await c.store.janitor()
        for kind, n in (await c.store.jobs_pending()).items():
            metrics.jobs_pending.labels(kind).set(n)
        oldest = await c.store.jobs_oldest_due()
        for kind in ("PARSE",):  # always exported, 0 when nothing waits (missing data must not look healthy)
            metrics.jobs_oldest.labels(kind).set(oldest.get(kind, 0.0))
        # Stamped only after a full pass: the 7-day ask expiry and the 30-day
        # audit retention both live here (alert LensRetentionStalled).
        metrics.worker_last.labels("cleanup").set(time.time())
        return 0

    if "janitor" in roles:
        # Start of the grace period: a cleanup that fails from its first pass
        # must still age into the alert instead of leaving no series at all.
        metrics.worker_last.labels("cleanup").set(time.time())

    handler = LensEvents(store=c.store)

    async def on_batch(batch: Sequence[Received]) -> set[str]:
        try:
            return await handler.handle(batch)
        except Exception:
            metrics.events.labels("batch", "failed").inc(len(batch))
            raise

    async def consume() -> None:
        consumer = SqsConsumer(
            SqsConfig(
                queue_url=settings.sqs_ingest_queue_url,
                endpoint=settings.sqs_endpoint,
                region=settings.sqs_region,
                access_key_id=settings.sqs_access_key_id,
                secret_access_key=settings.sqs_secret_access_key,
            ),
            on_batch,
        )
        task = asyncio.create_task(consumer.run())
        try:
            await stop.wait()
        finally:
            consumer.stop()
            task.cancel()
            with contextlib.suppress(asyncio.CancelledError):
                await task

    steps: dict[str, list[tuple[str, Callable[[], Awaitable[int]], float]]] = {
        "parse": [
            ("discovery", gated(c.discovery.run_once, "discovery"), DISCOVERY_IDLE_S),
            ("parse", gated(c.parser.run_once, "parse"), PARSE_IDLE_S),
            ("recheck", gated(c.recheck.run_once, "recheck"), RECHECK_IDLE_S),
            ("url", gated(c.url_fetch.run_once, "url"), URL_IDLE_S),
        ],
        "sync": [("sync", gated(c.sync.run_once, "sync"), SYNC_IDLE_S)] if settings.github.app_ready else [],
        "outbox": [("outbox", c.outbox.run_once, OUTBOX_IDLE_S)],
        "janitor": [("purge", c.purger.run_once, PURGE_IDLE_S), ("cleanup", cleanup, CLEANUP_INTERVAL_S)],
    }
    tasks = [
        asyncio.create_task(_loop(name, step, idle, stop))
        for r in roles
        if r != "events"
        for name, step, idle in steps[r]
    ]
    if "events" in roles:
        if settings.sqs_ingest_queue_url:
            tasks.append(asyncio.create_task(consume()))
            log.info("lens event consumer started")
        else:
            log.warning("SQS_LENS_INGEST_QUEUE_URL is empty: no event consumer, discovery polls every channel")
    try:
        await asyncio.gather(*tasks)
    except asyncio.CancelledError:
        pass
    finally:
        stop.set()
        await c.aclose()
        shutdown_tracing()


def run_worker() -> None:
    parser = argparse.ArgumentParser(prog="lens-worker")
    parser.add_argument("--role", default="all", choices=[*ROLES, "all"])
    args = parser.parse_args()
    roles = ROLES if args.role == "all" else (args.role,)
    with contextlib.suppress(KeyboardInterrupt):
        asyncio.run(_worker(roles))
