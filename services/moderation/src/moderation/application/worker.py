"""Consumes domain events: judges new and edited community messages, files what
it finds with Messaging, and learns how people judged its findings.

Every step is idempotent, so a redelivered event is safe: Messaging files one
finding per message text, and so does the findings table.
"""

from __future__ import annotations

import logging
import time
from collections.abc import Sequence
from datetime import UTC, datetime
from typing import Any

from glitch_ai.clients.community import ChannelDirectory
from glitch_ai.clients.errors import ClientError
from glitch_ai.clients.errors import NotFound as CommunityNotFound
from glitch_ai.clients.http import NotFound, Unavailable
from glitch_ai.events.sqs import EventEnvelope, Received
from moderation.adapters.postgres.store import Store
from moderation.application.cascade import Cascade, Item
from moderation.application.ports import Community, FloodCounter, Messaging, Subject
from moderation.domain.policy import Finding, Settings
from moderation.metrics import metrics

log = logging.getLogger("moderation.worker")

# Messaging's fixed author of assistant replies (message.AssistantUserID).
ASSISTANT_ID = "01930000-0000-7000-8000-00000000a551"
SETTINGS_TTL_S = 15.0
DIRECTORY_TTL_S = 30.0
MODERATOR = ("MANAGE_MESSAGES",)


def _str(p: dict[str, Any], key: str) -> str | None:
    v = p.get(key)
    return str(v) if v else None


def _time(v: str) -> datetime | None:
    try:
        t = datetime.fromisoformat(v)
    except ValueError:
        return None
    return t if t.tzinfo else t.replace(tzinfo=UTC)


class Worker:
    def __init__(
        self,
        *,
        store: Store,
        cascade: Cascade,
        community: Community,
        messaging: Messaging,
        flood: FloodCounter,
        enabled: bool = True,
        ai_enabled: bool = True,
    ) -> None:
        self.store = store
        self.cascade = cascade
        self.community = community
        self.messaging = messaging
        self.flood = flood
        self.enabled = enabled
        self.ai_enabled = ai_enabled
        self._settings: dict[str, tuple[float, Settings]] = {}
        self._dirs: dict[str, tuple[float, ChannelDirectory | None]] = {}

    async def handle(self, batch: Sequence[Received]) -> set[str]:
        """The message ids done with; the others are delivered again."""
        done: set[str] = set()
        todo: list[tuple[Received, Subject]] = []
        for r in batch:
            try:
                if r.envelope.event_type in ("message.created", "message.edited"):
                    s = self._subject(r.envelope)
                    if s is not None and self.enabled:
                        todo.append((r, s))
                        continue
                else:
                    await self._other(r.envelope)
                done.add(r.message_id)
            except Exception:
                log.exception("event failed", extra={"event_type": r.envelope.event_type})
        done |= await self._messages(todo)
        metrics.last_batch.set(time.time())
        return done

    # ---- messages ----------------------------------------------------------
    @staticmethod
    def _subject(env: EventEnvelope) -> Subject | None:
        p = env.payload
        community = _str(p, "community_id") or env.community_id
        channel = _str(p, "channel_id") or env.channel_id
        mid, body, author = _str(p, "id"), _str(p, "body"), _str(p, "author_id")
        if _str(p, "direct_conversation_id") or not (community and channel and mid):
            return None  # direct messages are never judged
        if not body or author == ASSISTANT_ID:
            return None  # nothing to read; a hidden message's text never travels
        revision = int(p.get("content_revision") or 1)
        return Subject(community, channel, mid, revision, author, body, _time(env.occurred_at))

    async def _messages(self, todo: Sequence[tuple[Received, Subject]]) -> set[str]:
        done: set[str] = set()
        items: list[Item] = []
        kept: list[tuple[Received, Subject]] = []
        for r, s in todo:
            try:
                item = await self._item(s)
            except (ClientError, Unavailable):
                metrics.dependency_errors.labels(dependency="community").inc()
                continue  # delivered again
            if item is None:
                metrics.messages.labels(outcome="off").inc()
                done.add(r.message_id)
            else:
                items.append(item)
                kept.append((r, s))
        for (r, s), finding in zip(kept, await self.cascade.run(items) if items else [], strict=True):
            try:
                outcome = await self._file(s, finding) if finding else "clean"
            except (ClientError, Unavailable) as e:
                metrics.dependency_errors.labels(
                    dependency="community" if isinstance(e, ClientError) else "messaging"
                ).inc()
                log.warning("finding not filed; will retry", extra={"error": type(e).__name__})
                continue
            metrics.messages.labels(outcome=outcome).inc()
            done.add(r.message_id)
        return done

    async def _item(self, s: Subject) -> Item | None:
        settings = await self._settings_of(s.community_id)
        if settings.mode == "OFF":
            return None
        directory = await self._directory(s.community_id)
        if directory is None or directory.community_state in ("DELETING", "DELETED"):
            return None
        ai = self.ai_enabled and directory.ai_enabled and s.channel_id not in directory.ai_disabled_channel_ids
        return Item(s.text, settings, ai, await self.flood.repeats(s))

    async def _file(self, s: Subject, f: Finding) -> str:
        if s.author_id and (await self.community.check(s.author_id, s.channel_id, MODERATOR)).allowed:
            return "moderator"  # the people who handle the queue are not in it
        try:
            result = await self.messaging.moderate(s, f)
        except NotFound:
            return "gone"
        if result.stale:
            return "stale"  # edited since: the edit has its own event
        if await self.store.add_finding(s, f):
            metrics.findings.labels(stage=f.stage, category=f.category, action=f.action).inc()
            if s.sent_at is not None:
                metrics.age.observe(max(0.0, (datetime.now(UTC) - s.sent_at).total_seconds()))
        return "hidden" if result.hidden else "flagged"

    async def _settings_of(self, community_id: str) -> Settings:
        at, cached = self._settings.get(community_id, (0.0, None))
        if cached is None or time.monotonic() - at > SETTINGS_TTL_S:
            if len(self._settings) > 50_000:
                self._settings.clear()
            cached = await self.store.settings(community_id)
            self._settings[community_id] = (time.monotonic(), cached)
        return cached

    async def _directory(self, community_id: str) -> ChannelDirectory | None:
        entry = self._dirs.get(community_id)
        if entry is None or time.monotonic() - entry[0] > DIRECTORY_TTL_S:
            if len(self._dirs) > 10_000:
                self._dirs.clear()
            try:
                found = await self.community.list_channels(community_id)
            except CommunityNotFound:
                found = None
            entry = self._dirs[community_id] = (time.monotonic(), found)
        return entry[1]

    # ---- other events --------------------------------------------------------
    async def _other(self, env: EventEnvelope) -> None:
        p, t = env.payload, env.event_type
        community = _str(p, "community_id") or env.community_id
        if t == "message.report_resolved":
            mid, rev = _str(p, "id"), int(p.get("content_revision") or 0)
            outcome = {"ACTIONED": "UPHELD", "DISMISSED": "OVERTURNED"}.get(str(p.get("state")))
            if mid and rev and outcome:
                await self._judged(await self.store.set_outcome(mid, outcome, revision=rev), outcome)
        elif t == "message.deleted" and p.get("reason") == "MODERATOR":
            mid = _str(p, "id")
            if mid:
                await self._judged(await self.store.set_outcome(mid, "UPHELD"), "UPHELD")
        elif t == "message.author_purged":
            author = _str(p, "author_id")
            if author:
                await self.store.forget_author(author)
        elif t == "community.deleting":
            if community:
                await self.store.forget_community(community)
                self._settings.pop(community, None)
        elif t == "community.ai_settings_changed" and community:
            self._dirs.pop(community, None)

    @staticmethod
    async def _judged(stages: Sequence[str], outcome: str) -> None:
        for stage in stages:
            metrics.outcomes.labels(stage=stage, outcome=outcome).inc()
