"""Settings page use cases. The actor is the verified user; Community decides
who manages the community (fail closed). A community the actor cannot manage
answers 403 to its members and 404 to everyone else."""

from __future__ import annotations

import re
from collections.abc import Sequence
from dataclasses import dataclass, replace
from datetime import datetime
from typing import Any

from moderation.adapters.postgres.store import Store
from moderation.application.cascade import Cascade, Item
from moderation.application.ports import Community, FindingRow, Summary
from moderation.domain.policy import CATEGORIES, MAX_DOMAINS, MAX_WORDS, Finding, Mode, Settings
from moderation.domain.text import normalize

MANAGE = ("MANAGE_COMMUNITY",)
_DOMAIN = re.compile(r"^(?:[a-z0-9_](?:[a-z0-9_-]{0,61}[a-z0-9_])?\.)+[a-z0-9-]{2,63}$")


class NotFoundError(Exception):
    pass


class Forbidden(Exception):
    pass


class InvalidInput(Exception):
    pass


@dataclass(frozen=True)
class View:
    settings: Settings
    ai_enabled: bool
    summary: Summary

    def to_json(self) -> dict[str, Any]:
        s = self.settings
        return {
            "community_id": s.community_id,
            "mode": s.mode,
            "categories": list(s.categories),
            "available_categories": list(CATEGORIES),
            "blocked_words": list(s.blocked_words),
            "blocked_domains": list(s.blocked_domains),
            "updated_at": s.updated_at,
            "version": s.version,
            # Without the community's AI consent only the word and link rules run.
            "ai_enabled": self.ai_enabled,
            "last_30_days": dict(self.summary.__dict__),
        }


class Service:
    def __init__(self, *, store: Store, community: Community, cascade: Cascade, ai_enabled: bool = True) -> None:
        self.store = store
        self.community = community
        self.cascade = cascade
        self.ai_enabled = ai_enabled

    async def _manager(self, user_id: str, community_id: str) -> None:
        d = await self.community.community_check(user_id, community_id, MANAGE)
        if d.allowed:
            return
        raise Forbidden if d.member_status == "ACTIVE" else NotFoundError

    async def _ai(self, community_id: str) -> bool:
        return self.ai_enabled and (await self.community.list_channels(community_id)).ai_enabled

    async def get(self, user_id: str, community_id: str) -> View:
        await self._manager(user_id, community_id)
        return View(
            await self.store.settings(community_id),
            await self._ai(community_id),
            await self.store.summary(community_id),
        )

    async def put(
        self,
        user_id: str,
        community_id: str,
        *,
        mode: Mode,
        categories: Sequence[str],
        blocked_words: Sequence[str],
        blocked_domains: Sequence[str],
        if_match: int,
    ) -> View:
        await self._manager(user_id, community_id)
        wanted = Settings(
            community_id=community_id,
            mode=mode,
            categories=tuple(c for c in CATEGORIES if c in categories),
            blocked_words=_words(blocked_words),
            blocked_domains=_domains(blocked_domains),
            version=if_match,
        )
        if len(wanted.categories) != len(set(categories)):
            raise InvalidInput
        saved = await self.store.put_settings(wanted, updated_by=user_id)
        return View(saved, await self._ai(community_id), await self.store.summary(community_id))

    async def findings(
        self, user_id: str, community_id: str, before: tuple[datetime, str] | None, limit: int
    ) -> list[FindingRow]:
        await self._manager(user_id, community_id)
        return await self.store.findings(community_id, before, limit)

    async def try_text(self, user_id: str, community_id: str, text: str) -> Finding | None:
        """What the saved settings would do with this text; nothing is stored."""
        await self._manager(user_id, community_id)
        s = await self.store.settings(community_id)
        if s.mode == "OFF":
            s = replace(s, mode="FLAG")
        return (await self.cascade.run([Item(text, s, await self._ai(community_id))]))[0]


def _words(raw: Sequence[str]) -> tuple[str, ...]:
    out = tuple(dict.fromkeys(w for w in (normalize(r) for r in raw) if w))
    if len(out) > MAX_WORDS or any(not 2 <= len(w) <= 64 for w in out):
        raise InvalidInput
    return out


def _domains(raw: Sequence[str]) -> tuple[str, ...]:
    out: list[str] = []
    for r in raw:
        d = re.sub(r"^https?://", "", r.strip().lower()).split("/")[0].lstrip("*.").rstrip(".")
        if not d:
            continue
        if not _DOMAIN.match(d):
            raise InvalidInput
        out.append(d)
    if len(set(out)) > MAX_DOMAINS:
        raise InvalidInput
    return tuple(dict.fromkeys(out))
