"""Lens control plane (contracts/lens-api.md routes #1-#3, #9).

Community decides every permission: read the channel (VIEW_CHANNEL +
READ_HISTORY) or manage it (MANAGE_CHANNELS). A channel the caller cannot
read is "not found"; Community down means 503 (fail closed).
"""

from __future__ import annotations

import time
from typing import Any, Protocol

from glitch_ai.clients.community import READ_NEED, ChannelDecision, ChannelDirectory
from glitch_ai.opsflags import ops_flags
from lens.adapters.postgres.store import ChannelSettings, NotFoundError, Source, Store
from lens.domain.model import CONSENT_VERSION

MANAGE_NEED = ("VIEW_CHANNEL", "MANAGE_CHANNELS")


class Forbidden(Exception):
    pass


class AiDisabled(Exception):
    pass


class ConsentOutdated(Exception):
    pass


class InvalidInput(Exception):
    pass


class LensOff(Exception):
    pass


class ConsentRequired(Exception):
    pass


class AlreadyBound(Exception):
    pass


class BindingLimit(Exception):
    pass


class Authz(Protocol):
    async def check(self, user_id: str, channel_id: str, need: Any = READ_NEED) -> ChannelDecision: ...

    async def list_channels(self, community_id: str) -> ChannelDirectory: ...


class Visibility(Protocol):
    async def guest_visible(self, pairs: Any) -> set[str]: ...


class AskUsage(Protocol):
    async def used(self, scope: str) -> int: ...


class _Directories:
    """Per-process TTL cache of Community's channel directory. Only the AI
    flags are read from it, the same flags Search caches for its ACL view; an
    error is never cached (fail closed), and Search re-checks AI on every ask."""

    MAX = 2048

    def __init__(self, ttl_s: float) -> None:
        self.ttl_s = ttl_s
        self._items: dict[str, tuple[float, ChannelDirectory]] = {}

    def get(self, community_id: str) -> ChannelDirectory | None:
        hit = self._items.get(community_id)
        if hit is None or hit[0] <= time.monotonic():
            return None
        return hit[1]

    def put(self, community_id: str, d: ChannelDirectory) -> None:
        if len(self._items) >= self.MAX:
            now = time.monotonic()
            self._items = {k: v for k, v in self._items.items() if v[0] > now}
            if len(self._items) >= self.MAX:
                self._items.clear()
        self._items[community_id] = (time.monotonic() + self.ttl_s, d)


class LensService:
    def __init__(
        self,
        *,
        store: Store,
        community: Authz,
        visibility: Visibility,
        ask_budget: AskUsage,
        ask_cap: int,
        directory_ttl_s: float = 0.0,
    ) -> None:
        self.store, self.community, self.visibility = store, community, visibility
        self.ask_budget, self.ask_cap = ask_budget, ask_cap
        self._dirs = _Directories(directory_ttl_s) if directory_ttl_s > 0 else None

    # -- access --------------------------------------------------------------
    async def readable(self, user_id: str, channel_id: str) -> str:
        """Community id of a channel the user can read; NotFoundError otherwise."""
        d = await self.community.check(user_id, channel_id, READ_NEED)
        if not d.allowed or not d.community_id:
            raise NotFoundError()  # DMs (no community) never get Lens
        return d.community_id

    async def manageable(self, user_id: str, channel_id: str) -> str:
        community_id = await self.readable(user_id, channel_id)
        d = await self.community.check(user_id, channel_id, MANAGE_NEED)
        if not d.allowed:
            raise Forbidden()
        return community_id

    async def ai_on(self, community_id: str, channel_id: str) -> bool:
        if not await ops_flags.allowed("lens", community_id, channel_id):
            return False
        directory = self._dirs.get(community_id) if self._dirs else None
        if directory is None:
            directory = await self.community.list_channels(community_id)
            if self._dirs:
                self._dirs.put(community_id, directory)
        return directory.ai_enabled and channel_id not in directory.ai_disabled_channel_ids

    async def manageable_lens(self, user_id: str, channel_id: str) -> str:
        """Manager of a channel with Lens and AI on (adding resources); community id."""
        community_id = await self.manageable(user_id, channel_id)
        s = await self.store.get_settings(channel_id)
        if s is None or not s.lens_enabled:
            raise LensOff()
        if not await self.ai_on(community_id, channel_id):
            raise AiDisabled()
        return community_id

    # -- #10 -------------------------------------------------------------------
    async def sync_now(self, user_id: str, source_id: str, gate: Any = None) -> None:
        """Poll a GitHub or URL binding now. `gate` (the route's rate limit) runs
        after the authorization check and before anything is scheduled."""
        src = await self.store.get_source(source_id)
        if src is None or src.state == "REMOVING" or src.kind == "ATTACHMENT":
            raise NotFoundError()
        await self.readable(user_id, src.channel_id)
        if src.granted_by != user_id:
            d = await self.community.check(user_id, src.channel_id, MANAGE_NEED)
            if not d.allowed:
                raise Forbidden()
        if gate is not None:
            await gate()
        await self.store.schedule_source(source_id, actor=user_id)

    # -- #1 ------------------------------------------------------------------
    async def get(self, user_id: str, channel_id: str) -> dict[str, Any]:
        community_id = await self.readable(user_id, channel_id)
        s = await self.store.get_settings(channel_id)
        guest = channel_id in await self.visibility.guest_visible([(channel_id, community_id)])
        counts = await self.store.source_counts(channel_id)
        return {
            "channel_id": channel_id,
            "lens_enabled": bool(s and s.lens_enabled),
            "cloud_for_private": bool(s and s.cloud_for_private),
            "guest_visible": guest,
            "ai_enabled": await self.ai_on(community_id, channel_id),
            # The version the consent screen must show; the PUT echoes it.
            "consent_version": CONSENT_VERSION,
            "accepted_consent_version": s.consent_version if s else None,
            "resources": {
                "attachments": counts.get("ATTACHMENT", 0),
                "bindings": counts.get("GITHUB", 0) + counts.get("URL", 0),
            },
            "budgets": {"ask_used": await self.ask_budget.used(community_id), "ask_cap": self.ask_cap},
            "version": s.version if s else 0,
        }

    # -- #2 ------------------------------------------------------------------
    async def put(
        self,
        user_id: str,
        channel_id: str,
        *,
        lens_enabled: bool,
        cloud_for_private: bool,
        consent_version: str,
        if_match: int | None,
    ) -> tuple[ChannelSettings, str]:
        """Returns the settings and the action for metrics."""
        community_id = await self.manageable(user_id, channel_id)
        if (lens_enabled or cloud_for_private) and consent_version != CONSENT_VERSION:
            raise ConsentOutdated()
        if cloud_for_private and not lens_enabled:
            raise InvalidInput()
        if lens_enabled and not await self.ai_on(community_id, channel_id):
            raise AiDisabled()
        s, was = await self.store.put_settings(
            channel_id=channel_id,
            community_id=community_id,
            lens_enabled=lens_enabled,
            cloud_for_private=cloud_for_private,
            consent_version=consent_version or CONSENT_VERSION,
            actor=user_id,
            if_match=if_match,
        )
        action = "enable" if lens_enabled and not was else "disable" if was and not lens_enabled else "update"
        return s, action

    # -- #3 ------------------------------------------------------------------
    async def sources(self, user_id: str, channel_id: str, cursor: str | None, limit: int) -> dict[str, Any]:
        await self.readable(user_id, channel_id)
        if not 1 <= limit <= 50:
            raise InvalidInput()
        rows = await self.store.list_sources(channel_id, cursor, limit + 1)
        more = len(rows) > limit
        rows = rows[:limit]
        return {"items": [r.to_json() for r in rows], "next_cursor": rows[-1].id if more and rows else None}

    # -- #9 ------------------------------------------------------------------
    async def remove(self, user_id: str, source_id: str) -> None:
        src: Source | None = await self.store.get_source(source_id)
        if src is None or src.state == "REMOVING":
            raise NotFoundError()
        await self.readable(user_id, src.channel_id)  # hides sources of channels the caller cannot read
        if src.granted_by != user_id:
            d = await self.community.check(user_id, src.channel_id, MANAGE_NEED)
            if not d.allowed:
                raise Forbidden()
        await self.store.remove_source(source_id, "UNBOUND", actor=user_id)

    # -- #14 audit -------------------------------------------------------------
    async def audit(self, user_id: str, channel_id: str, cursor: str | None, limit: int) -> dict[str, Any]:
        """The channel's Lens audit trail, newest first. Managers only (the same
        right that changes what the trail records); others get 403, and a
        channel the caller cannot read stays 404."""
        await self.manageable(user_id, channel_id)
        if not 1 <= limit <= 100:
            raise InvalidInput()
        rows = await self.store.list_audit(channel_id, cursor, limit + 1)
        more = len(rows) > limit
        rows = rows[:limit]
        return {"items": [r.to_json() for r in rows], "next_cursor": rows[-1].id if more and rows else None}

    # -- internal: Search reads chunks ----------------------------------------
    async def chunks(self, artifact_id: str, version: int) -> dict[str, Any]:
        meta, chunks = await self.store.artifact_chunks(artifact_id, version)
        return {**meta, "chunks": [{"ordinal": c.ordinal, "anchor": c.anchor, "text": c.text} for c in chunks]}
