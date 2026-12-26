"""Domain events that drive Lens (scale review S1, contracts/events-lens.md).

Queue `glitch-local-lens-ingest` receives:

- `message.created`: with `attachment_ids`, the channel's scan runs now (the
  scan keeps its CLEAN / size / format checks; the event carries no file).
- `message.deleted`: the message's attachments stop serving at once.
- `message.author_purged`: the channel's files are re-checked at the next pass.
- `channel.deleted`, `community.deleting`: Lens turns off and purges.
- `community.ai_settings_changed`: the next scan re-reads the AI switches.

Every action is idempotent (SQS is at-least-once), so a redelivered batch is
harmless. One batch = a few set-based statements, never one per message.
Polling stays as a slow reconciliation (`LENS_DISCOVERY_RECONCILE_S`).
"""

from __future__ import annotations

import logging
import uuid
from collections.abc import Sequence
from typing import Any, Protocol

from glitch_ai.events.sqs import Received
from lens.metrics import metrics

log = logging.getLogger("lens.events")

HANDLED = frozenset(
    {
        "message.created",
        "message.deleted",
        "message.author_purged",
        "channel.deleted",
        "community.deleting",
        "community.ai_settings_changed",
    }
)


class EventStore(Protocol):
    async def nudge_scans(self, channel_ids: Sequence[str]) -> int: ...

    async def nudge_community_scans(self, community_ids: Sequence[str]) -> int: ...

    async def remove_message_sources(self, message_ids: Sequence[str]) -> int: ...

    async def recheck_channel_attachments(self, channel_ids: Sequence[str]) -> int: ...

    async def disable_channel(self, channel_id: str, reason: str = "AI_DISABLED") -> int: ...

    async def disable_community(self, community_id: str, reason: str = "AI_DISABLED") -> int: ...


def _uuid(v: Any) -> str | None:
    if not isinstance(v, str):
        return None
    try:
        return str(uuid.UUID(v))
    except ValueError:
        return None


class LensEvents:
    def __init__(self, *, store: EventStore) -> None:
        self.store = store

    async def handle(self, batch: Sequence[Received]) -> set[str]:
        scan: set[str] = set()
        deleted_messages: set[str] = set()
        recheck: set[str] = set()
        channels_gone: set[str] = set()
        communities_gone: set[str] = set()
        communities_changed: set[str] = set()
        for r in batch:
            env, p = r.envelope, r.envelope.payload
            et = env.event_type
            if et not in HANDLED:
                metrics.events.labels("other", "skipped").inc()
                continue
            channel = _uuid(p.get("channel_id")) or _uuid(env.channel_id)
            community = _uuid(p.get("community_id")) or _uuid(env.community_id)
            if et == "message.created":
                # DMs carry no community; Lens only covers community channels.
                if channel and community and p.get("attachment_ids"):
                    scan.add(channel)
            elif et == "message.deleted":
                mid = _uuid(p.get("id")) or _uuid(env.aggregate_id)
                if mid:
                    deleted_messages.add(mid)
            elif et == "message.author_purged":
                if channel:
                    recheck.add(channel)
            elif et == "channel.deleted":
                if channel:
                    channels_gone.add(channel)
            elif et == "community.deleting":
                if community:
                    communities_gone.add(community)
            elif et == "community.ai_settings_changed" and community:
                communities_changed.add(community)
        # Revocations first: a batch that deletes and re-creates never serves stale files.
        for c in sorted(communities_gone):
            await self.store.disable_community(c, "AI_DISABLED")
        for ch in sorted(channels_gone):
            await self.store.disable_channel(ch, "AI_DISABLED")
        removed = await self.store.remove_message_sources(sorted(deleted_messages))
        await self.store.recheck_channel_attachments(sorted(recheck - channels_gone))
        await self.store.nudge_community_scans(sorted(communities_changed - communities_gone))
        nudged = await self.store.nudge_scans(sorted(scan - channels_gone))
        for r in batch:
            if r.envelope.event_type in HANDLED:
                metrics.events.labels(r.envelope.event_type, "ok").inc()
        if removed or nudged:
            log.info("lens events applied", extra={"removed_sources": removed, "nudged_channels": nudged})
        return {r.message_id for r in batch}
