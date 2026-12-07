"""Process entrypoints: api (uvicorn) and worker (detector, answer, curator).

`qa-worker --role=detector|answer|curator|all` (default all) runs the loops
in one process; each role can also run alone (AI-3 §2).
"""

from __future__ import annotations

import argparse
import asyncio
import contextlib
import logging
import os
import signal
import time
from collections.abc import Awaitable, Callable

import uvicorn
from prometheus_client import start_http_server

from glitch_ai.telemetry import setup_logging
from glitch_ai.tracing import setup_tracing, shutdown_tracing
from qa.adapters.http.app import create_app
from qa.config import Settings
from qa.container import build
from qa.metrics import metrics

log = logging.getLogger("qa")

ROLES = ("detector", "answer", "curator")
ANSWER_IDLE_S = 2.0
CURATOR_IDLE_S = 5.0


def _metrics(port: int) -> None:
    # Loopback only: Prometheus reaches it through host.docker.internal (GL-ADR-061).
    start_http_server(port, addr=os.environ.get("METRICS_BIND") or "127.0.0.1")


def run_api() -> None:
    settings = Settings.from_env()
    setup_logging("qa", settings.log_level)
    setup_tracing("qa", "api")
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
    setup_logging("qa", settings.log_level, unit="worker")
    setup_tracing("qa", "worker")
    _metrics(settings.worker_metrics_port)
    c = await build(settings, pool_size=6)
    stop = asyncio.Event()
    loop = asyncio.get_running_loop()
    for sig in (signal.SIGINT, signal.SIGTERM):
        with contextlib.suppress(NotImplementedError, RuntimeError):
            loop.add_signal_handler(sig, stop.set)
    if not settings.enabled:
        log.warning("QA_ENABLED=false: detection and answering are off")
    model, dims = c.llm.embed_model
    try:
        await c.card_index.ensure(model_id=model, dims=dims, shards=settings.es_shards)
    except Exception:
        log.warning("cards index unavailable; answers continue without cards", exc_info=True)

    async def detect() -> int:
        if settings.enabled:
            await c.detector.poll_once()
        # Liveness of the loop (QaDetectorStalled), also while switched off.
        metrics.poll_lag.set(time.time())
        return 0  # always wait for the next poll interval

    async def answer() -> int:
        return await c.answerer.run_once() if settings.enabled else 0

    async def curate() -> int:
        return await c.curator.run_once() if settings.enabled else 0

    steps = {
        "detector": (detect, float(settings.poll_interval_s)),
        "answer": (answer, ANSWER_IDLE_S),
        "curator": (curate, CURATOR_IDLE_S),
    }
    tasks = [asyncio.create_task(_loop(r, *steps[r], stop)) for r in roles]
    try:
        await asyncio.gather(*tasks)
    except asyncio.CancelledError:
        pass
    finally:
        stop.set()
        await c.aclose()
        shutdown_tracing()


def run_worker() -> None:
    parser = argparse.ArgumentParser(prog="qa-worker")
    parser.add_argument("--role", default="all", choices=[*ROLES, "all"])
    args = parser.parse_args()
    roles = ROLES if args.role == "all" else (args.role,)
    with contextlib.suppress(KeyboardInterrupt):
        asyncio.run(_worker(roles))
