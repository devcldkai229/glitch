"""PostgreSQL (schema `moderation`), asyncpg with parameterized SQL. Never holds text of a message."""

from __future__ import annotations

import uuid
from datetime import datetime

import asyncpg

from glitch_ai.ids import uuid7
from moderation.application.ports import FindingRow, Subject, Summary
from moderation.domain.policy import Finding, Settings

_SETTINGS = "community_id, mode, categories, blocked_words, blocked_domains, version, updated_at, updated_by"


class VersionConflict(Exception):
    """The settings changed since the caller read them (If-Match)."""


async def create_pool(dsn: str, *, max_size: int = 8) -> asyncpg.Pool:
    pool = await asyncpg.create_pool(dsn, min_size=1, max_size=max_size, command_timeout=10)
    if pool is None:
        raise RuntimeError("postgres pool not created")
    return pool


def _settings(r: asyncpg.Record) -> Settings:
    return Settings(
        community_id=str(r["community_id"]),
        mode=r["mode"],
        categories=tuple(r["categories"]),
        blocked_words=tuple(r["blocked_words"]),
        blocked_domains=tuple(r["blocked_domains"]),
        version=int(r["version"]),
        updated_at=r["updated_at"].isoformat(),
        updated_by=str(r["updated_by"]),
    )


class Store:
    def __init__(self, pool: asyncpg.Pool) -> None:
        self.pool = pool

    async def ping(self) -> bool:
        try:
            return bool(await self.pool.fetchval("SELECT true"))
        except Exception:
            return False

    # ---- settings ------------------------------------------------------------
    async def settings(self, community_id: str) -> Settings:
        r = await self.pool.fetchrow(
            f"SELECT {_SETTINGS} FROM moderation.community_settings WHERE community_id = $1",  # noqa: S608
            uuid.UUID(community_id),
        )
        return _settings(r) if r else Settings(community_id=community_id)

    async def put_settings(self, s: Settings, *, updated_by: str) -> Settings:
        """s.version is the version the caller read; 0 = never saved."""
        args = (
            uuid.UUID(s.community_id),
            s.mode,
            list(s.categories),
            list(s.blocked_words),
            list(s.blocked_domains),
            uuid.UUID(updated_by),
        )
        if s.version == 0:
            r = await self.pool.fetchrow(
                f"""
                INSERT INTO moderation.community_settings
                    (community_id, mode, categories, blocked_words, blocked_domains, updated_by)
                VALUES ($1, $2, $3, $4, $5, $6) ON CONFLICT (community_id) DO NOTHING RETURNING {_SETTINGS}
                """,  # noqa: S608
                *args,
            )
        else:
            r = await self.pool.fetchrow(
                f"""
                UPDATE moderation.community_settings
                   SET mode = $2, categories = $3, blocked_words = $4, blocked_domains = $5, updated_by = $6,
                       updated_at = now(), version = version + 1
                 WHERE community_id = $1 AND version = $7 RETURNING {_SETTINGS}
                """,  # noqa: S608
                *args,
                s.version,
            )
        if r is None:
            raise VersionConflict
        return _settings(r)

    # ---- findings --------------------------------------------------------------
    async def add_finding(self, s: Subject, f: Finding) -> bool:
        done = await self.pool.execute(
            """
            INSERT INTO moderation.findings
                (id, community_id, channel_id, message_id, content_revision, author_id,
                 stage, category, score, action, model)
            VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
            ON CONFLICT (message_id, content_revision) DO NOTHING
            """,
            uuid.UUID(uuid7()),
            uuid.UUID(s.community_id),
            uuid.UUID(s.channel_id),
            uuid.UUID(s.message_id),
            s.content_revision,
            uuid.UUID(s.author_id) if s.author_id else None,
            f.stage,
            f.category,
            f.score,
            f.action,
            f.model,
        )
        return str(done) == "INSERT 0 1"

    async def set_outcome(self, message_id: str, outcome: str, *, revision: int | None = None) -> list[str]:
        """The first verdict counts. Returns the stages judged now."""
        rows = await self.pool.fetch(
            """
            UPDATE moderation.findings SET outcome = $2, outcome_at = now()
             WHERE message_id = $1 AND outcome IS NULL AND ($3::bigint IS NULL OR content_revision = $3)
            RETURNING stage
            """,
            uuid.UUID(message_id),
            outcome,
            revision,
        )
        return [str(r["stage"]) for r in rows]

    async def findings(self, community_id: str, before: tuple[datetime, str] | None, limit: int) -> list[FindingRow]:
        rows = await self.pool.fetch(
            """
            SELECT id, channel_id, message_id, stage, category, score, action, outcome, created_at
              FROM moderation.findings
             WHERE community_id = $1 AND ($2::timestamptz IS NULL OR (created_at, id) < ($2, $3::uuid))
             ORDER BY created_at DESC, id DESC LIMIT $4
            """,
            uuid.UUID(community_id),
            before[0] if before else None,
            uuid.UUID(before[1]) if before else None,
            limit,
        )
        return [
            FindingRow(
                id=str(r["id"]),
                channel_id=str(r["channel_id"]),
                message_id=str(r["message_id"]),
                stage=r["stage"],
                category=r["category"],
                score=float(r["score"]),
                action=r["action"],
                outcome=r["outcome"],
                created_at=r["created_at"],
            )
            for r in rows
        ]

    async def summary(self, community_id: str) -> Summary:
        r = await self.pool.fetchrow(
            """
            SELECT count(*) FILTER (WHERE action = 'FLAG') AS flagged,
                   count(*) FILTER (WHERE action = 'HIDE') AS hidden,
                   count(*) FILTER (WHERE outcome = 'UPHELD') AS upheld,
                   count(*) FILTER (WHERE outcome = 'OVERTURNED') AS overturned,
                   count(*) FILTER (WHERE outcome IS NULL) AS waiting
              FROM moderation.findings WHERE community_id = $1 AND created_at > now() - interval '30 days'
            """,
            uuid.UUID(community_id),
        )
        return Summary(**{k: int(v) for k, v in r.items()}) if r else Summary()

    # ---- erasure and retention ---------------------------------------------------
    async def forget_author(self, user_id: str) -> None:
        """An erased account: the counts stay, the person does not."""
        await self.pool.execute(
            "UPDATE moderation.findings SET author_id = NULL WHERE author_id = $1", uuid.UUID(user_id)
        )

    async def forget_community(self, community_id: str) -> None:
        async with self.pool.acquire() as c, c.transaction():
            await c.execute("DELETE FROM moderation.findings WHERE community_id = $1", uuid.UUID(community_id))
            await c.execute(
                "DELETE FROM moderation.community_settings WHERE community_id = $1", uuid.UUID(community_id)
            )

    async def purge(self, batch: int = 5000) -> int:
        done = await self.pool.execute(
            """
            DELETE FROM moderation.findings WHERE id IN (
                SELECT id FROM moderation.findings WHERE purge_after < now() ORDER BY purge_after LIMIT $1)
            """,
            batch,
        )
        return int(done.split()[-1])
