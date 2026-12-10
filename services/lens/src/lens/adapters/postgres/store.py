"""Lens persistence (schema `lens`, asyncpg). Every multi-row change is one
transaction on one connection; outbox rows commit with the state they
announce. SQL is parameterized; nothing is built from user input.
"""

from __future__ import annotations

import json
import uuid
from collections.abc import Sequence
from dataclasses import dataclass
from datetime import datetime
from typing import Any

import asyncpg

from glitch_ai.ids import uuid7
from glitch_ai.tracing import inject
from lens.domain.model import SERVING_STATES, Binding, Chunk


async def create_pool(dsn: str, *, max_size: int = 8) -> asyncpg.Pool:
    pool = await asyncpg.create_pool(dsn, min_size=1, max_size=max_size, command_timeout=10)
    if pool is None:
        raise RuntimeError("postgres pool not created")
    return pool


class VersionConflict(Exception):
    pass


class NotFoundError(Exception):
    pass


@dataclass(frozen=True)
class ChannelSettings:
    channel_id: str
    community_id: str
    lens_enabled: bool
    cloud_for_private: bool
    consent_version: str
    version: int


@dataclass(frozen=True)
class Source:
    id: str
    channel_id: str
    community_id: str
    kind: str
    ref: str
    title: str
    state: str
    sensitivity: str
    artifacts: int
    last_synced_at: datetime | None
    error_code: str | None
    granted_by: str | None

    def to_json(self) -> dict[str, Any]:
        return {
            "id": self.id,
            "kind": self.kind,
            "title": self.title,
            "state": self.state,
            "sensitivity": self.sensitivity,
            "artifacts": self.artifacts,
            "last_synced_at": self.last_synced_at.isoformat() if self.last_synced_at else None,
            "error_code": self.error_code,
        }


@dataclass(frozen=True)
class Job:
    id: uuid.UUID
    kind: str
    source_id: str
    community_id: str
    attempts: int
    payload: dict[str, Any]


@dataclass(frozen=True)
class SavedArtifact:
    artifact_id: str
    version: int
    created: bool  # False: same content as the active version, nothing changed


def _settings(r: asyncpg.Record | None) -> ChannelSettings:
    if r is None:
        raise NotFoundError()
    return ChannelSettings(
        channel_id=str(r["channel_id"]),
        community_id=str(r["community_id"]),
        lens_enabled=r["lens_enabled"],
        cloud_for_private=r["cloud_for_private"],
        consent_version=r["consent_version"],
        version=int(r["version"]),
    )


def _source(r: asyncpg.Record) -> Source:
    return Source(
        id=str(r["id"]),
        channel_id=str(r["channel_id"]),
        community_id=str(r["community_id"]),
        kind=r["kind"],
        ref=r["ref"],
        title=r["title"],
        state=r["state"],
        sensitivity=r["sensitivity"],
        artifacts=int(r["artifacts"] or 0),
        last_synced_at=r["last_synced_at"],
        error_code=r["error_code"],
        granted_by=str(r["granted_by"]) if r["granted_by"] else None,
    )


_SOURCE_COLUMNS = (
    "s.id, s.channel_id, s.community_id, s.kind, s.ref, s.title, s.state, s.sensitivity, "
    "s.last_synced_at, s.error_code, s.granted_by, "
    "(SELECT count(*) FROM lens.artifacts a WHERE a.source_id = s.id AND a.state = 'ACTIVE') AS artifacts"
)


def _traceparent() -> str | None:
    """W3C traceparent of the current span, carried by the outbox row."""
    return inject({}).get("traceparent")


_INSERT_OUTBOX = (
    "INSERT INTO lens.outbox (id, event_type, community_id, channel_id, payload, traceparent) "
    "VALUES ($1, $2, $3, $4, $5::jsonb, $6)"
)


class Store:
    def __init__(self, pool: asyncpg.Pool) -> None:
        self.pool = pool

    async def ping(self) -> bool:
        try:
            await self.pool.fetchval("SELECT 1")
            return True
        except Exception:
            return False

    # -- channel settings ----------------------------------------------------
    async def get_settings(self, channel_id: str) -> ChannelSettings | None:
        r = await self.pool.fetchrow("SELECT * FROM lens.channel_settings WHERE channel_id = $1", channel_id)
        return _settings(r) if r else None

    async def put_settings(
        self,
        *,
        channel_id: str,
        community_id: str,
        lens_enabled: bool,
        cloud_for_private: bool,
        consent_version: str,
        actor: str,
        if_match: int | None,
    ) -> tuple[ChannelSettings, bool]:
        """Create (if_match None) or update at a version. Returns (row, was_enabled).

        Turning Lens off stops serving in the same transaction: every source
        of the channel goes REMOVING and the purge worker deletes it.
        """
        async with self.pool.acquire() as conn, conn.transaction():
            prev = await conn.fetchrow(
                "SELECT * FROM lens.channel_settings WHERE channel_id = $1 FOR UPDATE", channel_id
            )
            if prev is None:
                if if_match not in (None, 0):
                    raise VersionConflict()
                r = await conn.fetchrow(
                    "INSERT INTO lens.channel_settings (channel_id, community_id, lens_enabled, cloud_for_private, "
                    "consent_version, enabled_by, enabled_at) VALUES ($1, $2, $3, $4, $5, "
                    "CASE WHEN $3 THEN $6::uuid END, CASE WHEN $3 THEN now() END) RETURNING *",
                    channel_id,
                    community_id,
                    lens_enabled,
                    cloud_for_private,
                    consent_version,
                    actor,
                )
                return _settings(r), False
            if if_match is None or int(prev["version"]) != if_match:
                raise VersionConflict()
            was = bool(prev["lens_enabled"])
            r = await conn.fetchrow(
                "UPDATE lens.channel_settings SET lens_enabled = $2, cloud_for_private = $3, consent_version = $4, "
                "enabled_by = CASE WHEN $2 AND NOT lens_enabled THEN $5::uuid ELSE enabled_by END, "
                "enabled_at = CASE WHEN $2 AND NOT lens_enabled THEN now() ELSE enabled_at END, "
                # Re-enabling rediscovers attachments from the start; their old sources were purged.
                "attachments_after_seq = CASE WHEN $2 AND NOT lens_enabled THEN 0 ELSE attachments_after_seq END, "
                "attachments_scan_at = CASE WHEN $2 AND NOT lens_enabled THEN now() ELSE attachments_scan_at END, "
                "version = version + 1, updated_at = now() WHERE channel_id = $1 RETURNING *",
                channel_id,
                lens_enabled,
                cloud_for_private,
                consent_version,
                actor,
            )
            if was and not lens_enabled:
                await self._remove_channel(conn, channel_id, "LENS_DISABLED")
            return _settings(r), was

    async def _remove_channel(self, conn: Any, channel_id: str, reason: str) -> int:
        # Answers quote channel content: they go with the channel's Lens data.
        await conn.execute("DELETE FROM lens.asks WHERE channel_id = $1", channel_id)
        status = await conn.execute(
            "UPDATE lens.sources SET state = 'REMOVING', removed_at = now(), remove_reason = $2, "
            "version = version + 1, updated_at = now() WHERE channel_id = $1 AND state <> 'REMOVING'",
            channel_id,
            reason,
        )
        return int(status.split()[-1])

    async def disable_channel(self, channel_id: str, reason: str = "AI_DISABLED") -> int:
        """Channel AI off (or channel gone): Lens off, serving stops, purge follows."""
        async with self.pool.acquire() as conn, conn.transaction():
            await conn.execute(
                "UPDATE lens.channel_settings SET lens_enabled = false, version = version + 1, updated_at = now() "
                "WHERE channel_id = $1 AND lens_enabled",
                channel_id,
            )
            return await self._remove_channel(conn, channel_id, reason)

    async def disable_community(self, community_id: str, reason: str = "AI_DISABLED") -> int:
        """Community AI off: stop serving every channel of it and purge."""
        async with self.pool.acquire() as conn, conn.transaction():
            await conn.execute(
                "UPDATE lens.channel_settings SET lens_enabled = false, version = version + 1, updated_at = now() "
                "WHERE community_id = $1 AND lens_enabled",
                community_id,
            )
            await conn.execute(
                "DELETE FROM lens.asks WHERE channel_id IN "
                "(SELECT channel_id FROM lens.channel_settings WHERE community_id = $1)",
                community_id,
            )
            status = await conn.execute(
                "UPDATE lens.sources SET state = 'REMOVING', removed_at = now(), remove_reason = $2, "
                "version = version + 1, updated_at = now() WHERE community_id = $1 AND state <> 'REMOVING'",
                community_id,
                reason,
            )
            return int(status.split()[-1])

    # -- sources -------------------------------------------------------------
    async def list_sources(self, channel_id: str, after: str | None, limit: int) -> list[Source]:
        rows = await self.pool.fetch(
            f"SELECT {_SOURCE_COLUMNS} FROM lens.sources s WHERE s.channel_id = $1 AND s.state <> 'REMOVING' "  # noqa: S608 - constant column list
            "AND ($2::uuid IS NULL OR s.id > $2::uuid) ORDER BY s.id LIMIT $3",
            channel_id,
            after,
            limit,
        )
        return [_source(r) for r in rows]

    async def source_counts(self, channel_id: str) -> dict[str, int]:
        rows = await self.pool.fetch(
            "SELECT kind, count(*) AS n FROM lens.sources WHERE channel_id = $1 AND state <> 'REMOVING' GROUP BY kind",
            channel_id,
        )
        return {r["kind"]: int(r["n"]) for r in rows}

    async def get_source(self, source_id: str) -> Source | None:
        r = await self.pool.fetchrow(
            f"SELECT {_SOURCE_COLUMNS} FROM lens.sources s WHERE s.id = $1",  # noqa: S608 - constant column list
            source_id,
        )
        return _source(r) if r else None

    async def ask_exclusions(self, channel_id: str, limit: int = 500) -> list[tuple[str, bool]]:
        """(id, stopped) of a channel's sources that Search may have to skip at
        ask time: stopped ones whose chunks can still be indexed (stopped=True),
        and private repos and URLs (stopped=False; skipped when the channel is
        guest-visible). A recall aid only: `sources_info` checks every hit."""
        rows = await self.pool.fetch(
            "SELECT id, state IN ('PAUSED', 'ERROR', 'REVOKED', 'REMOVING') AS stopped "
            "FROM lens.sources WHERE channel_id = $1 AND ("
            "state IN ('PAUSED', 'ERROR', 'REVOKED', 'REMOVING') "
            "OR (kind <> 'ATTACHMENT' AND sensitivity = 'PRIVATE')) "
            "ORDER BY updated_at DESC LIMIT $2",
            channel_id,
            limit,
        )
        return [(str(r["id"]), bool(r["stopped"])) for r in rows]

    async def sources_info(self, source_ids: Sequence[str]) -> dict[str, dict[str, Any]]:
        """Serving sources only (revocation is exact here, whatever Search still
        holds): channel, kind, sensitivity, ref (asset id), title, url."""
        if not source_ids:
            return {}
        rows = await self.pool.fetch(
            "SELECT id, channel_id, kind, sensitivity, ref, title, url FROM lens.sources "
            "WHERE id = ANY($1::uuid[]) AND state = ANY($2::text[])",
            list(source_ids),
            list(SERVING_STATES),
        )
        return {
            str(r["id"]): {
                "channel_id": str(r["channel_id"]),
                "kind": r["kind"],
                "sensitivity": r["sensitivity"],
                "ref": r["ref"],
                "title": r["title"],
                "url": r["url"],
            }
            for r in rows
        }

    # -- asks (D1) -------------------------------------------------------------
    async def save_ask(
        self,
        *,
        ask_id: str,
        user_id: str,
        channel_id: str,
        community_id: str,
        question_hash: bytes,
        status: str,
        model_scope: str,
        answer: dict[str, Any],
    ) -> None:
        """Kept 7 days for the asker only (the janitor deletes expired rows)."""
        await self.pool.execute(
            "INSERT INTO lens.asks (id, user_id, channel_id, community_id, question_hash, status, model_scope, "
            "answer, expires_at) VALUES ($1, $2, $3, $4, $5, $6, $7, $8::jsonb, now() + interval '7 days')",
            ask_id,
            user_id,
            channel_id,
            community_id,
            question_hash,
            status,
            model_scope,
            json.dumps(answer),
        )

    async def put_feedback(self, *, ask_id: str, user_id: str, rating: int, reason: str | None) -> bool:
        """Only the asker, only while the ask exists. False: not found for this user."""
        status = await self.pool.execute(
            "INSERT INTO lens.ask_feedback (ask_id, user_id, rating, reason) "
            "SELECT id, user_id, $3, $4 FROM lens.asks WHERE id = $1 AND user_id = $2 AND expires_at > now() "
            "ON CONFLICT (ask_id) DO UPDATE SET rating = EXCLUDED.rating, reason = EXCLUDED.reason, "
            "updated_at = now()",
            ask_id,
            user_id,
            rating,
            reason,
        )
        return not status.endswith(" 0")

    async def add_attachment_source(
        self,
        *,
        channel_id: str,
        community_id: str,
        asset_id: str,
        title: str,
        sensitivity: str,
        message_id: str | None = None,
    ) -> bool:
        """New attachment → source + PARSE job (one transaction). False if known."""
        async with self.pool.acquire() as conn, conn.transaction():
            sid = uuid7()
            got = await conn.fetchval(
                "INSERT INTO lens.sources (id, channel_id, community_id, kind, ref, title, sensitivity, next_sync_at, "
                "message_id) VALUES ($1, $2, $3, 'ATTACHMENT', $4, $5, $6, now() + interval '1 hour', $7) "
                "ON CONFLICT (channel_id, kind, ref) DO NOTHING RETURNING id",
                sid,
                channel_id,
                community_id,
                asset_id,
                title[:200],
                sensitivity,
                message_id,
            )
            if got is None:
                return False
            await self._enqueue(conn, "PARSE", str(sid), community_id, str(sid), {"asset_id": asset_id})
            return True

    async def add_github_source(
        self,
        *,
        channel_id: str,
        community_id: str,
        installation_id: int,
        account_login: str,
        repo_id: int,
        repo_full_name: str,
        repo_private: bool,
        branch: str,
        path_globs: Sequence[str],
        sensitivity: str,
        granted_by: str,
    ) -> Source | None:
        """GitHub binding (C1), due for its first sync now. None: already bound here."""
        async with self.pool.acquire() as conn, conn.transaction():
            await conn.execute(
                "INSERT INTO lens.github_installations (installation_id, account_login, created_by) "
                "VALUES ($1, $2, $3) ON CONFLICT (installation_id) DO UPDATE SET "
                "account_login = EXCLUDED.account_login, suspended_at = NULL, "
                "version = lens.github_installations.version + 1, updated_at = now()",
                installation_id,
                account_login[:100],
                granted_by,
            )
            sid = await conn.fetchval(
                "INSERT INTO lens.sources (id, channel_id, community_id, kind, ref, title, sensitivity, granted_by, "
                "installation_id, repo_id, repo_private, branch, path_globs, next_sync_at) "
                "VALUES ($1, $2, $3, 'GITHUB', $4, $5, $6, $7, $8, $9, $10, $11, $12::text[], now()) "
                "ON CONFLICT (channel_id, kind, ref) DO NOTHING RETURNING id",
                uuid7(),
                channel_id,
                community_id,
                f"{repo_id}@{branch}",
                f"{repo_full_name[:180]}@{branch}"[:200],
                sensitivity,
                granted_by,
                installation_id,
                repo_id,
                repo_private,
                branch,
                list(path_globs),
            )
            if sid is None:
                return None
            r = await conn.fetchrow(
                f"SELECT {_SOURCE_COLUMNS} FROM lens.sources s WHERE s.id = $1",  # noqa: S608 - constant column list
                sid,
            )
            return _source(r) if r is not None else None

    async def _enqueue(
        self,
        conn: Any,
        kind: str,
        source_id: str,
        community_id: str,
        dedupe_key: str,
        payload: dict[str, Any],
    ) -> None:
        await conn.execute(
            "INSERT INTO lens.jobs (id, kind, source_id, community_id, dedupe_key, payload) "
            "VALUES ($1, $2, $3, $4, $5, $6::jsonb) ON CONFLICT (kind, dedupe_key) "
            "WHERE state IN ('PENDING', 'DEFERRED') DO NOTHING",
            uuid7(),
            kind,
            source_id,
            community_id,
            dedupe_key,
            json.dumps(payload),
        )

    async def remove_source(self, source_id: str, reason: str) -> bool:
        status = await self.pool.execute(
            "UPDATE lens.sources SET state = 'REMOVING', removed_at = now(), remove_reason = $2, "
            "version = version + 1, updated_at = now() WHERE id = $1 AND state <> 'REMOVING'",
            source_id,
            reason,
        )
        return status.endswith(" 1")

    async def set_source_state(self, source_id: str, state: str, error_code: str | None = None) -> None:
        await self.pool.execute(
            "UPDATE lens.sources SET state = $2, error_code = $3, version = version + 1, updated_at = now() "
            "WHERE id = $1 AND state <> 'REMOVING'",
            source_id,
            state,
            error_code,
        )

    async def due_attachment_checks(self, limit: int) -> list[tuple[str, str, str]]:
        """(source_id, channel_id, asset_id) of attachments due for an existence check."""
        rows = await self.pool.fetch(
            "UPDATE lens.sources SET next_sync_at = now() + interval '1 hour' WHERE id = ANY(ARRAY("
            "SELECT id FROM lens.sources WHERE kind = 'ATTACHMENT' AND state IN ('ACTIVE', 'PENDING', 'DEFERRED', "
            "'ERROR') AND next_sync_at <= now() ORDER BY next_sync_at LIMIT $1 FOR UPDATE SKIP LOCKED)) "
            "RETURNING id, channel_id, ref",
            limit,
        )
        return [(str(r["id"]), str(r["channel_id"]), r["ref"]) for r in rows]

    # -- GitHub sync (C2) ----------------------------------------------------
    async def due_github_sources(self, limit: int, every_s: int) -> list[Binding]:
        """Claim GitHub bindings due for a poll (the next one is pushed `every_s` away)."""
        rows = await self.pool.fetch(
            "UPDATE lens.sources SET next_sync_at = now() + make_interval(secs => $2) WHERE id = ANY(ARRAY("
            "SELECT id FROM lens.sources WHERE kind = 'GITHUB' AND state IN ('ACTIVE', 'PENDING', 'DEFERRED', "
            "'ERROR') AND next_sync_at <= now() ORDER BY next_sync_at LIMIT $1 FOR UPDATE SKIP LOCKED)) "
            "RETURNING id, channel_id, community_id, installation_id, repo_id, branch, path_globs, "
            "last_synced_ref, etag, sensitivity",
            limit,
            float(every_s),
        )
        return [
            Binding(
                id=str(r["id"]),
                channel_id=str(r["channel_id"]),
                community_id=str(r["community_id"]),
                installation_id=int(r["installation_id"]),
                repo_id=int(r["repo_id"]),
                branch=r["branch"],
                path_globs=tuple(r["path_globs"] or ()),
                last_synced_ref=r["last_synced_ref"],
                etag=r["etag"],
                private=r["sensitivity"] == "PRIVATE",
            )
            for r in rows
        ]

    async def schedule_github(
        self, *, repo_ids: Sequence[int] = (), branch: str | None = None, installation_id: int | None = None
    ) -> int:
        """Webhook: poll now. Never carries content; the sync reads GitHub itself."""
        status = await self.pool.execute(
            "UPDATE lens.sources SET next_sync_at = now() WHERE kind = 'GITHUB' AND state <> 'REMOVING' "
            "AND (cardinality($1::bigint[]) = 0 OR repo_id = ANY($1::bigint[])) "
            "AND ($2::text IS NULL OR branch = $2) AND ($3::bigint IS NULL OR installation_id = $3)",
            list(repo_ids),
            branch,
            installation_id,
        )
        return int(status.split()[-1])

    async def schedule_source(self, source_id: str) -> None:
        await self.pool.execute(
            "UPDATE lens.sources SET next_sync_at = now() WHERE id = $1 AND kind <> 'ATTACHMENT' "
            "AND state <> 'REMOVING'",
            source_id,
        )

    # -- public URLs (C3) ------------------------------------------------------
    async def add_url_source(
        self, *, channel_id: str, community_id: str, url: str, title: str, granted_by: str
    ) -> Source | None:
        """Public URL binding, due now. Public web content is PUBLIC (Q4). None: already bound."""
        sid = await self.pool.fetchval(
            "INSERT INTO lens.sources (id, channel_id, community_id, kind, ref, title, sensitivity, granted_by, "
            "url, next_sync_at) VALUES ($1, $2, $3, 'URL', $4, $5, 'PUBLIC', $6, $4, now()) "
            "ON CONFLICT (channel_id, kind, ref) DO NOTHING RETURNING id",
            uuid7(),
            channel_id,
            community_id,
            url,
            title[:200],
            granted_by,
        )
        return await self.get_source(str(sid)) if sid is not None else None

    async def due_url_sources(self, limit: int, every_s: int) -> list[tuple[str, str, str, str | None, str | None]]:
        """Claim URL bindings due for a fetch: (id, community_id, url, etag, last_modified)."""
        rows = await self.pool.fetch(
            "UPDATE lens.sources SET next_sync_at = now() + make_interval(secs => $2) WHERE id = ANY(ARRAY("
            "SELECT id FROM lens.sources WHERE kind = 'URL' AND state IN ('ACTIVE', 'PENDING', 'DEFERRED', "
            "'ERROR') AND next_sync_at <= now() ORDER BY next_sync_at LIMIT $1 FOR UPDATE SKIP LOCKED)) "
            "RETURNING id, community_id, url, etag, last_synced_ref",
            limit,
            float(every_s),
        )
        return [(str(r["id"]), str(r["community_id"]), r["url"], r["etag"], r["last_synced_ref"]) for r in rows]

    async def active_paths(self, source_id: str) -> dict[str, str]:
        rows = await self.pool.fetch(
            "SELECT path, id FROM lens.artifacts WHERE source_id = $1 AND state = 'ACTIVE'", source_id
        )
        return {r["path"]: str(r["id"]) for r in rows}

    async def delete_artifact_paths(self, source_id: str, paths: Sequence[str]) -> int:
        """Files gone upstream: delete every version now and tell Search (one transaction)."""
        if not paths:
            return 0
        async with self.pool.acquire() as conn, conn.transaction():
            src = await conn.fetchrow(
                "SELECT channel_id, community_id, state FROM lens.sources WHERE id = $1 FOR UPDATE", source_id
            )
            if src is None or src["state"] == "REMOVING":
                return 0
            rows = await conn.fetch(
                "DELETE FROM lens.artifacts WHERE source_id = $1 AND path = ANY($2::text[]) RETURNING id",
                source_id,
                list(paths),
            )
            ids = [str(r["id"]) for r in rows]
            if ids:
                await conn.execute(
                    _INSERT_OUTBOX,
                    uuid7(),
                    "lens.artifact.deleted",
                    src["community_id"],
                    src["channel_id"],
                    json.dumps({"source_id": source_id, "channel_id": str(src["channel_id"]), "artifact_ids": ids}),
                    _traceparent(),
                )
            return len(ids)

    async def mark_synced(self, source_id: str, ref: str, etag: str | None) -> None:
        await self.pool.execute(
            "UPDATE lens.sources SET state = 'ACTIVE', error_code = NULL, last_synced_ref = NULLIF($2, ''), "
            "etag = $3, last_synced_at = now(), version = version + 1, updated_at = now() "
            "WHERE id = $1 AND state <> 'REMOVING'",
            source_id,
            ref,
            etag,
        )

    async def defer_source(self, source_id: str, seconds: float, error_code: str) -> None:
        """Wait (budget, GitHub down) without losing the last synced commit."""
        await self.pool.execute(
            "UPDATE lens.sources SET state = CASE WHEN state = 'PENDING' THEN 'PENDING' ELSE 'DEFERRED' END, "
            "error_code = $3, next_sync_at = now() + make_interval(secs => $2), version = version + 1, "
            "updated_at = now() WHERE id = $1 AND state <> 'REMOVING'",
            source_id,
            seconds,
            error_code,
        )

    # -- discovery -----------------------------------------------------------
    async def channels_to_scan(self, limit: int, every_s: int) -> list[tuple[str, str, int]]:
        """(channel_id, community_id, after_seq) of enabled channels due for discovery."""
        rows = await self.pool.fetch(
            "UPDATE lens.channel_settings SET attachments_scan_at = now() + make_interval(secs => $2) "
            "WHERE channel_id = ANY(ARRAY(SELECT channel_id FROM lens.channel_settings WHERE lens_enabled "
            "AND attachments_scan_at <= now() ORDER BY attachments_scan_at LIMIT $1 FOR UPDATE SKIP LOCKED)) "
            "RETURNING channel_id, community_id, attachments_after_seq",
            limit,
            float(every_s),
        )
        return [(str(r["channel_id"]), str(r["community_id"]), int(r["attachments_after_seq"])) for r in rows]

    # -- event-driven discovery (S1) -------------------------------------------
    async def nudge_scans(self, channel_ids: Sequence[str]) -> int:
        """message.created with attachments: scan these enabled channels now."""
        if not channel_ids:
            return 0
        status = await self.pool.execute(
            "UPDATE lens.channel_settings SET attachments_scan_at = now() "
            "WHERE channel_id = ANY($1::uuid[]) AND lens_enabled AND attachments_scan_at > now()",
            list(channel_ids),
        )
        return int(status.split()[-1])

    async def nudge_community_scans(self, community_ids: Sequence[str]) -> int:
        """community.ai_settings_changed: the next scan re-reads the AI switches."""
        if not community_ids:
            return 0
        status = await self.pool.execute(
            "UPDATE lens.channel_settings SET attachments_scan_at = now() "
            "WHERE community_id = ANY($1::uuid[]) AND lens_enabled AND attachments_scan_at > now()",
            list(community_ids),
        )
        return int(status.split()[-1])

    async def remove_message_sources(self, message_ids: Sequence[str]) -> int:
        """message.deleted: its attachments stop serving now (purge within 5 min)."""
        if not message_ids:
            return 0
        status = await self.pool.execute(
            "UPDATE lens.sources SET state = 'REMOVING', removed_at = now(), remove_reason = 'ASSET_DELETED', "
            "version = version + 1, updated_at = now() "
            "WHERE message_id = ANY($1::uuid[]) AND kind = 'ATTACHMENT' AND state <> 'REMOVING'",
            list(message_ids),
        )
        return int(status.split()[-1])

    async def recheck_channel_attachments(self, channel_ids: Sequence[str]) -> int:
        """message.author_purged: re-check this channel's files at the next pass."""
        if not channel_ids:
            return 0
        status = await self.pool.execute(
            "UPDATE lens.sources SET next_sync_at = now() "
            "WHERE channel_id = ANY($1::uuid[]) AND kind = 'ATTACHMENT' AND state <> 'REMOVING' "
            "AND next_sync_at > now()",
            list(channel_ids),
        )
        return int(status.split()[-1])

    async def retry_scans(self, channel_ids: Sequence[str], seconds: float) -> None:
        """A failed scan comes back soon, not at the next reconciliation."""
        if channel_ids:
            await self.pool.execute(
                "UPDATE lens.channel_settings SET attachments_scan_at = LEAST(attachments_scan_at, "
                "now() + make_interval(secs => $2)) WHERE channel_id = ANY($1::uuid[])",
                list(channel_ids),
                float(seconds),
            )

    async def discovery_lag(self) -> float:
        """Seconds the most overdue enabled channel has waited for its scan (0 = none due)."""
        v = await self.pool.fetchval(
            "SELECT extract(epoch FROM now() - min(attachments_scan_at)) FROM lens.channel_settings "
            "WHERE lens_enabled AND attachments_scan_at <= now()"
        )
        return max(float(v or 0), 0.0)

    async def advance_scan(self, channel_id: str, after_seq: int, *, more: bool) -> None:
        await self.pool.execute(
            "UPDATE lens.channel_settings SET attachments_after_seq = GREATEST(attachments_after_seq, $2), "
            "attachments_scan_at = CASE WHEN $3 THEN now() ELSE attachments_scan_at END WHERE channel_id = $1",
            channel_id,
            after_seq,
            more,
        )

    # -- jobs ----------------------------------------------------------------
    async def lease_jobs(self, kind: str, limit: int, lease_s: float) -> list[Job]:
        rows = await self.pool.fetch(
            "UPDATE lens.jobs SET state = 'PENDING', attempts = attempts + 1, "
            "run_after = now() + make_interval(secs => $3), lease_until = now() + make_interval(secs => $3), "
            "updated_at = now() WHERE id = ANY(ARRAY(SELECT id FROM lens.jobs WHERE kind = $1 "
            "AND state IN ('PENDING', 'DEFERRED') AND run_after <= now() ORDER BY run_after LIMIT $2 "
            "FOR UPDATE SKIP LOCKED)) RETURNING id, kind, source_id, community_id, attempts, payload",
            kind,
            limit,
            lease_s,
        )
        out = []
        for r in rows:
            payload = r["payload"]
            out.append(
                Job(
                    id=r["id"],
                    kind=r["kind"],
                    source_id=str(r["source_id"]),
                    community_id=str(r["community_id"]),
                    attempts=int(r["attempts"]),
                    payload=json.loads(payload) if isinstance(payload, str) else dict(payload),
                )
            )
        return out

    async def finish_job(self, job_id: uuid.UUID, state: str, error_code: str | None = None) -> None:
        await self.pool.execute(
            "UPDATE lens.jobs SET state = $2, error_code = $3, lease_until = NULL, updated_at = now() WHERE id = $1",
            job_id,
            state,
            error_code,
        )

    async def defer_job(self, job_id: uuid.UUID, seconds: float, error_code: str) -> None:
        """Budget or dependency wait: run again later without counting as a failure."""
        await self.pool.execute(
            "UPDATE lens.jobs SET state = 'DEFERRED', attempts = GREATEST(attempts - 1, 0), error_code = $3, "
            "run_after = now() + make_interval(secs => $2), lease_until = NULL, updated_at = now() WHERE id = $1",
            job_id,
            seconds,
            error_code,
        )

    async def jobs_pending(self) -> dict[str, int]:
        rows = await self.pool.fetch(
            "SELECT kind, count(*) AS n FROM lens.jobs WHERE state IN ('PENDING', 'DEFERRED') GROUP BY kind"
        )
        return {r["kind"]: int(r["n"]) for r in rows}

    async def jobs_oldest_due(self) -> dict[str, float]:
        """Per kind, seconds the oldest runnable job has waited past its run_after
        (idx_jobs_due). Budget waits are DEFERRED into the future, so they do not count."""
        rows = await self.pool.fetch(
            "SELECT kind, extract(epoch FROM now() - min(run_after)) AS age FROM lens.jobs "
            "WHERE state IN ('PENDING', 'DEFERRED') AND run_after <= now() GROUP BY kind"
        )
        return {r["kind"]: max(float(r["age"] or 0), 0.0) for r in rows}

    # -- artifacts -----------------------------------------------------------
    async def save_artifact(
        self,
        *,
        source_id: str,
        path: str,
        content_sha256: bytes,
        parser: str,
        title: str,
        commit_sha: str | None,
        chunks: Sequence[Chunk],
    ) -> SavedArtifact | None:
        """Store a new version of one file and announce it. None: the source is gone."""
        async with self.pool.acquire() as conn, conn.transaction():
            src = await conn.fetchrow(
                "SELECT channel_id, community_id, sensitivity, state FROM lens.sources WHERE id = $1 FOR UPDATE",
                source_id,
            )
            if src is None or src["state"] == "REMOVING":
                return None
            active = await conn.fetchrow(
                "SELECT id, artifact_version, content_sha256 FROM lens.artifacts "
                "WHERE source_id = $1 AND path = $2 AND state = 'ACTIVE'",
                source_id,
                path,
            )
            if active is not None and bytes(active["content_sha256"]) == content_sha256:
                await conn.execute(
                    "UPDATE lens.sources SET state = 'ACTIVE', error_code = NULL, last_synced_at = now(), "
                    "version = version + 1, updated_at = now() WHERE id = $1",
                    source_id,
                )
                return SavedArtifact(str(active["id"]), int(active["artifact_version"]), created=False)
            version = int(
                await conn.fetchval(
                    "SELECT COALESCE(max(artifact_version), 0) + 1 FROM lens.artifacts "
                    "WHERE source_id = $1 AND path = $2",
                    source_id,
                    path,
                )
            )
            supersedes: list[str] = []
            if active is not None:
                await conn.execute("UPDATE lens.artifacts SET state = 'SUPERSEDED' WHERE id = $1", active["id"])
                supersedes.append(str(active["id"]))
            aid = uuid7()
            await conn.execute(
                "INSERT INTO lens.artifacts (id, source_id, channel_id, community_id, path, artifact_version, "
                "content_sha256, parser, commit_sha, title, sensitivity, chunk_count) "
                "VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)",
                aid,
                source_id,
                src["channel_id"],
                src["community_id"],
                path,
                version,
                content_sha256,
                parser,
                commit_sha,
                title[:300],
                src["sensitivity"],
                len(chunks),
            )
            await conn.copy_records_to_table(
                "artifact_chunks",
                schema_name="lens",
                columns=["artifact_id", "ordinal", "anchor", "text"],
                records=[(aid, c.ordinal, c.anchor, c.text) for c in chunks],
            )
            await conn.execute(
                "UPDATE lens.sources SET state = 'ACTIVE', error_code = NULL, last_synced_at = now(), "
                "version = version + 1, updated_at = now() WHERE id = $1",
                source_id,
            )
            kind = await conn.fetchval("SELECT kind FROM lens.sources WHERE id = $1", source_id)
            await conn.execute(
                _INSERT_OUTBOX,
                uuid7(),
                "lens.artifact.ready",
                src["community_id"],
                src["channel_id"],
                json.dumps(
                    {
                        "artifact_id": str(aid),
                        "channel_id": str(src["channel_id"]),
                        "community_id": str(src["community_id"]),
                        "source": kind,
                        "source_id": source_id,
                        "artifact_version": version,
                        "supersedes": supersedes,
                        "sensitivity": src["sensitivity"],
                        "chunks": len(chunks),
                    }
                ),
                _traceparent(),
            )
            return SavedArtifact(str(aid), version, created=True)

    async def artifact_chunks(self, artifact_id: str, version: int) -> tuple[dict[str, Any], list[Chunk]]:
        """Chunks for Search. NotFoundError: gone or purged; VersionConflict: superseded."""
        a = await self.pool.fetchrow(
            "SELECT a.*, s.kind, s.state AS source_state FROM lens.artifacts a "
            "JOIN lens.sources s ON s.id = a.source_id WHERE a.id = $1",
            artifact_id,
        )
        if a is None or a["state"] == "DELETED" or a["source_state"] not in SERVING_STATES:
            raise NotFoundError()
        if a["state"] != "ACTIVE" or int(a["artifact_version"]) != version:
            raise VersionConflict()
        rows = await self.pool.fetch(
            "SELECT ordinal, anchor, text FROM lens.artifact_chunks WHERE artifact_id = $1 ORDER BY ordinal",
            artifact_id,
        )
        meta = {
            "artifact_id": artifact_id,
            "artifact_version": version,
            "channel_id": str(a["channel_id"]),
            "community_id": str(a["community_id"]),
            "source": a["kind"],
            "source_id": str(a["source_id"]),
            "title": a["title"],
            "path": a["path"],
            "commit": a["commit_sha"],
            "sensitivity": a["sensitivity"],
        }
        return meta, [Chunk(int(r["ordinal"]), r["anchor"], r["text"]) for r in rows]

    # -- purge (Q3) ----------------------------------------------------------
    async def purge_batch(self, limit: int = 20) -> list[float]:
        """Delete REMOVING sources (artifacts, chunks and jobs cascade) and tell
        Search, one transaction per source. Returns seconds since each removal."""
        ages: list[float] = []
        rows = await self.pool.fetch(
            "SELECT id FROM lens.sources WHERE state = 'REMOVING' ORDER BY removed_at LIMIT $1", limit
        )
        for row in rows:
            async with self.pool.acquire() as conn, conn.transaction():
                r = await conn.fetchrow(
                    "DELETE FROM lens.sources WHERE id = $1 AND state = 'REMOVING' "
                    "RETURNING id, channel_id, community_id, remove_reason, "
                    "extract(epoch FROM now() - removed_at) AS age",
                    row["id"],
                )
                if r is None:
                    continue
                await conn.execute(
                    _INSERT_OUTBOX,
                    uuid7(),
                    "lens.source.removed",
                    r["community_id"],
                    r["channel_id"],
                    json.dumps(
                        {
                            "source_id": str(r["id"]),
                            "channel_id": str(r["channel_id"]),
                            "reason": r["remove_reason"] or "UNBOUND",
                        }
                    ),
                    _traceparent(),
                )
                ages.append(float(r["age"] or 0))
        return ages

    async def oldest_removing_age(self) -> float:
        v = await self.pool.fetchval(
            "SELECT extract(epoch FROM now() - min(removed_at)) FROM lens.sources WHERE state = 'REMOVING'"
        )
        return float(v or 0)

    # -- outbox --------------------------------------------------------------
    async def outbox_batch(self, limit: int = 20) -> list[asyncpg.Record]:
        return list(
            await self.pool.fetch(
                "SELECT id, event_type, community_id, channel_id, payload, traceparent, created_at FROM lens.outbox "
                "WHERE published_at IS NULL AND next_attempt_at <= now() ORDER BY next_attempt_at LIMIT $1",
                limit,
            )
        )

    async def outbox_done(self, event_id: uuid.UUID) -> None:
        await self.pool.execute("UPDATE lens.outbox SET published_at = now() WHERE id = $1", event_id)

    async def outbox_retry(self, event_id: uuid.UUID, backoff_s: float) -> None:
        await self.pool.execute(
            "UPDATE lens.outbox SET attempts = attempts + 1, "
            "next_attempt_at = now() + make_interval(secs => $2) WHERE id = $1",
            event_id,
            backoff_s,
        )

    async def outbox_pending(self) -> int:
        return int(await self.pool.fetchval("SELECT count(*) FROM lens.outbox WHERE published_at IS NULL") or 0)

    # -- janitor -------------------------------------------------------------
    async def janitor(self) -> int:
        n = 0
        for sql in (
            "DELETE FROM lens.asks WHERE expires_at < now()",
            "DELETE FROM lens.jobs WHERE state IN ('DONE', 'FAILED') AND updated_at < now() - interval '7 days'",
            "DELETE FROM lens.outbox WHERE published_at < now() - interval '7 days'",
            # Superseded versions stay 1 day so a late Search fetch can 409 cleanly.
            "DELETE FROM lens.artifacts WHERE state = 'SUPERSEDED' AND created_at < now() - interval '1 day'",
        ):
            n += int((await self.pool.execute(sql)).split()[-1])
        return n
