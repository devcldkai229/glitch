"""Process entrypoints: api (uvicorn) and worker (voice capture + captions)."""

from __future__ import annotations

import asyncio
import contextlib
import logging
import os
import signal

import uvicorn
from prometheus_client import start_http_server

from glitch_ai.speech.stt import WhisperStt, recognizer_from_env
from glitch_ai.telemetry import setup_logging
from glitch_ai.tracing import setup_tracing, shutdown_tracing
from interpreter.adapters.http.app import create_app
from interpreter.application.worker import Worker
from interpreter.config import Settings
from interpreter.container import build

log = logging.getLogger("interpreter")


def _metrics(port: int) -> None:
    # Loopback only: Prometheus reaches it through host.docker.internal (GL-ADR-061).
    start_http_server(port, addr=os.environ.get("METRICS_BIND") or "127.0.0.1")


def run_api() -> None:
    settings = Settings.from_env()
    setup_logging("interpreter", settings.log_level)
    setup_tracing("interpreter", "api")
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


async def _worker() -> None:
    settings = Settings.from_env()
    setup_logging("interpreter", settings.log_level, unit="worker")
    setup_tracing("interpreter", "worker")
    _metrics(settings.worker_metrics_port)
    c = await build(settings, pool_size=4)
    # Meta STT first, local faster-whisper as the fallback (GL-ADR-063).
    stt = recognizer_from_env(
        WhisperStt(
            settings.stt_model,
            device=settings.stt_device,
            compute_type=settings.stt_compute_type,
            threads=settings.stt_threads,
        )
    )
    stop = asyncio.Event()
    loop = asyncio.get_running_loop()
    for sig in (signal.SIGINT, signal.SIGTERM):
        with contextlib.suppress(NotImplementedError, RuntimeError):
            loop.add_signal_handler(sig, stop.set)
    worker = Worker(
        sessions=c.sessions,
        store=c.store,
        media=c.media,
        bus=c.bus,
        stt=stt,
        translator=c.translator,
        max_sessions=settings.worker_max_sessions,
    )
    try:
        await worker.run(stop)
    except asyncio.CancelledError:
        pass
    finally:
        stt.close()
        await c.aclose()
        shutdown_tracing()


def run_worker() -> None:
    with contextlib.suppress(KeyboardInterrupt):
        asyncio.run(_worker())
