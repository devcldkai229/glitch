"""Real Postgres 17 via testcontainers. Skips without Docker."""

from __future__ import annotations

import os
from collections.abc import AsyncIterator, Iterator
from pathlib import Path

import asyncpg
import pytest

from catchup.adapters.postgres.store import Store

MIGRATIONS = Path(__file__).resolve().parents[2] / "migrations"
# Same digest as Compose and the Go test helpers (DRIFT-02).
POSTGRES_IMAGE = "postgres:17-alpine@sha256:266d3c257594e195b309ae9d1805e54c788f1d7b375f56bf6c367aac6c917e7b"


def _docker_ok() -> bool:
    try:
        import docker

        docker.from_env().ping()
        return True
    except Exception:
        return False


def _docker_required() -> bool:
    # DRIFT-16: CI (CI=true) or GLITCH_REQUIRE_DOCKER=1 must not turn a missing
    # Docker daemon into a silent pass.
    req = os.environ.get("GLITCH_REQUIRE_DOCKER", "").lower() in ("1", "true")
    return req or os.environ.get("CI", "").lower() == "true"


if not _docker_ok():
    if _docker_required():
        pytest.fail("Docker not available but CI requires integration tests", pytrace=False)
    pytest.skip("Docker not available: integration tests skipped", allow_module_level=True)


def goose_up_sql() -> list[str]:
    out = []
    for f in sorted(MIGRATIONS.glob("*.sql")):
        text = f.read_text(encoding="utf8")
        out.append(text.split("-- +goose Up", 1)[1].split("-- +goose Down", 1)[0])
    return out


@pytest.fixture(scope="session")
def pg_dsn() -> Iterator[str]:
    from testcontainers.postgres import PostgresContainer

    with PostgresContainer(POSTGRES_IMAGE, driver=None) as pg:
        yield pg.get_connection_url()


@pytest.fixture
async def store(pg_dsn: str) -> AsyncIterator[Store]:
    conn = await asyncpg.connect(pg_dsn)
    await conn.execute("DROP SCHEMA IF EXISTS catchup CASCADE; CREATE SCHEMA catchup;")
    for sql in goose_up_sql():
        await conn.execute(sql)
    await conn.close()
    pool = await asyncpg.create_pool(pg_dsn, min_size=1, max_size=4)
    assert pool is not None
    yield Store(pool)
    await pool.close()
