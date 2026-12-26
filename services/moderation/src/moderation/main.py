"""Process entrypoints: api (uvicorn) and worker (SQS consumer + hourly purge)."""

from __future__ import annotations

import asyncio
import contextlib
import logging
import os
import signal

import uvicorn
from prometheus_client import start_http_server

from glitch_ai.events.sqs import SqsConfig, SqsConsumer
from glitch_ai.telemetry import setup_logging
from glitch_ai.tracing import setup_tracing, shutdown_tracing
from moderation.adapters.http.app import create_app
from moderation.application.judge import ModelJudge
from moderation.config import Settings
from moderation.container import Container, build
from moderation.metrics import metrics

log = logging.getLogger("moderation")

PURGE_EVERY_S = 3600.0
HEARTBEAT_S = 30.0


def _metrics(port: int) -> None:
    # Loopback only: Prometheus reaches it through host.docker.internal (GL-ADR-061).
    start_http_server(port, addr=os.environ.get("METRICS_BIND") or "127.0.0.1")


def run_api() -> None:
    settings = Settings.from_env()
    setup_logging("moderation", settings.log_level)
    setup_tracing("moderation", "api")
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


async def _housekeeping(c: Container, stop: asyncio.Event) -> None:
    """Purge old findings hourly; prove the worker is alive while the queue is quiet."""
    waited = PURGE_EVERY_S
    while not stop.is_set():
        if await c.store.ping():
            metrics.last_batch.set_to_current_time()
        if waited >= PURGE_EVERY_S:
            waited = 0.0
            try:
                while await c.store.purge() > 0:
                    pass
            except Exception:
                log.warning("purge failed", exc_info=True)
        with contextlib.suppress(TimeoutError):
            await asyncio.wait_for(stop.wait(), timeout=HEARTBEAT_S)
        waited += HEARTBEAT_S


async def _warm(c: Container) -> None:
    try:
        await ModelJudge(c.registry).warm()
        log.info("judging model loaded")
    except Exception as e:
        log.warning("judging model not loaded; doubtful texts are skipped", extra={"error": type(e).__name__})


async def _worker() -> None:
    settings = Settings.from_env()
    setup_logging("moderation", settings.log_level, unit="worker")
    setup_tracing("moderation", "worker")
    _metrics(settings.worker_metrics_port)
    c = await build(settings, pool_size=4)
    stop = asyncio.Event()
    loop = asyncio.get_running_loop()
    for sig in (signal.SIGINT, signal.SIGTERM):
        with contextlib.suppress(NotImplementedError, RuntimeError):
            loop.add_signal_handler(sig, stop.set)
    if not settings.enabled:
        log.warning("MODERATION_ENABLED=false: messages are acknowledged unread")
    elif not settings.ai_enabled:
        log.warning("MODERATION_AI_ENABLED=false: only the word and link rules run")
    consumer = SqsConsumer(
        SqsConfig(
            queue_url=settings.sqs_queue_url,
            endpoint=settings.sqs_endpoint,
            region=settings.sqs_region,
            access_key_id=settings.sqs_access_key_id,
            secret_access_key=settings.sqs_secret_access_key,
        ),
        c.worker.handle,
    )
    tasks = [asyncio.create_task(consumer.run()), asyncio.create_task(_housekeeping(c, stop))]
    if settings.enabled and settings.ai_enabled:
        tasks.append(asyncio.create_task(_warm(c)))
    log.info("moderation worker started")
    try:
        await stop.wait()
    except asyncio.CancelledError:
        pass
    finally:
        stop.set()
        consumer.stop()
        for t in tasks:
            t.cancel()
        await asyncio.gather(*tasks, return_exceptions=True)
        await c.aclose()
        shutdown_tracing()


def run_worker() -> None:
    with contextlib.suppress(KeyboardInterrupt):
        asyncio.run(_worker())
