"""Real Postgres 17 + Elasticsearch 8 via testcontainers. Skips without Docker."""

from __future__ import annotations

import os
import re
from collections.abc import AsyncIterator, Iterator
from pathlib import Path

import asyncpg
import pytest
from elasticsearch import AsyncElasticsearch

from search.adapters.es.index import (
    CHUNKS_ALIAS,
    MESSAGES_ALIAS,
    MESSAGES_INDEX,
    EsIndex,
    chunks_body,
    chunks_index_name,
    messages_body,
)
from search.adapters.postgres.store import SearchStore

MIGRATIONS = Path(__file__).resolve().parents[2] / "migrations"
ES_IMAGE = "docker.elastic.co/elasticsearch/elasticsearch:8.17.4"
DIMS = 64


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
        up = text.split("-- +goose Up", 1)[1].split("-- +goose Down", 1)[0]
        out.append(up)
    return out


# Same digest as Compose and the Go test helpers (DRIFT-02).
POSTGRES_IMAGE = "postgres:17-alpine@sha256:266d3c257594e195b309ae9d1805e54c788f1d7b375f56bf6c367aac6c917e7b"


@pytest.fixture(scope="session")
def pg_dsn() -> Iterator[str]:
    from testcontainers.postgres import PostgresContainer

    with PostgresContainer(POSTGRES_IMAGE, driver=None) as pg:
        yield pg.get_connection_url()


@pytest.fixture(scope="session")
def es_url() -> Iterator[str]:
    from testcontainers.core.container import DockerContainer
    from testcontainers.core.wait_strategies import HttpWaitStrategy

    c = (
        DockerContainer(
            ES_IMAGE,
            _wait_strategy=HttpWaitStrategy(9200, "/_cluster/health").for_status_code(200).with_startup_timeout(300),
        )
        .with_exposed_ports(9200)
        .with_env("discovery.type", "single-node")
        .with_env("xpack.security.enabled", "false")
        .with_env("ES_JAVA_OPTS", "-Xms512m -Xmx512m")
    )
    with c:
        yield f"http://{c.get_container_host_ip()}:{c.get_exposed_port(9200)}"


@pytest.fixture
async def store(pg_dsn: str) -> AsyncIterator[SearchStore]:
    conn = await asyncpg.connect(pg_dsn)
    await conn.execute("DROP SCHEMA IF EXISTS search CASCADE; CREATE SCHEMA search;")
    for sql in goose_up_sql():
        await conn.execute(sql)
    await conn.close()
    pool = await asyncpg.create_pool(pg_dsn, min_size=1, max_size=4)
    assert pool is not None
    yield SearchStore(pool)
    await pool.close()


@pytest.fixture
async def es(es_url: str) -> AsyncIterator[AsyncElasticsearch]:
    client = AsyncElasticsearch(es_url, request_timeout=30)
    yield client
    await client.close()


@pytest.fixture
async def index(es: AsyncElasticsearch) -> AsyncIterator[EsIndex]:
    existing = await es.indices.get(index="glitch-*", allow_no_indices=True, ignore_unavailable=True)
    for name in existing:
        await es.indices.delete(index=name)
    idx = EsIndex(es)
    icu = await idx.has_icu()
    await idx.ensure_index(MESSAGES_INDEX, MESSAGES_ALIAS, messages_body(1, icu))
    await idx.ensure_index(chunks_index_name("fake-embed", DIMS), CHUNKS_ALIAS, chunks_body(1, icu, DIMS))
    yield idx


async def refresh(es: AsyncElasticsearch) -> None:
    await es.indices.refresh(index="glitch-*")


_UUID = re.compile(r"^[0-9a-f-]{36}$")
