"""Real Postgres 17 via testcontainers. Skips without Docker."""

from __future__ import annotations

import os
from collections.abc import AsyncIterator, Iterator
from pathlib import Path

import asyncpg
import pytest

from moderation.adapters.postgres.store import Store, create_pool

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


if not _docker_ok():
    # DRIFT-16: CI must not turn a missing Docker daemon into a silent pass.
    if os.environ.get("CI", "").lower() == "true" or os.environ.get("GLITCH_REQUIRE_DOCKER", "") in ("1", "true"):
        pytest.fail("Docker not available but CI requires integration tests", pytrace=False)
    pytest.skip("Docker not available: integration tests skipped", allow_module_level=True)


@pytest.fixture(scope="session")
def pg_dsn() -> Iterator[str]:
    from testcontainers.postgres import PostgresContainer

    with PostgresContainer(POSTGRES_IMAGE, driver=None) as pg:
        yield pg.get_connection_url()


@pytest.fixture
async def store(pg_dsn: str) -> AsyncIterator[Store]:
    """A fresh schema in the throwaway test container."""
    conn = await asyncpg.connect(pg_dsn)
    await conn.execute("DROP SCHEMA IF EXISTS moderation CASCADE; CREATE SCHEMA moderation;")
    for f in sorted(MIGRATIONS.glob("*.sql")):
        text = f.read_text(encoding="utf8")
        await conn.execute(text.split("-- +goose Up", 1)[1].split("-- +goose Down", 1)[0])
    await conn.close()
    pool = await create_pool(pg_dsn, max_size=4)
    yield Store(pool)
    await pool.close()
