"""Indexer: domain events → message projection + chunk dirty marks (search §3.1).

Per SQS poll: dedupe by event id, decide against the ledger, one ES _bulk,
then one Postgres transaction for ledger + dirty marks + processed events.
Each step is idempotent, so redelivery after a crash between steps is safe.
The queue carries every durable event in the system; unknown types are
acknowledged and skipped.
"""

from __future__ import annotations

import logging
from collections.abc import Sequence
from dataclasses import dataclass
from typing import Any, Protocol

from glitch_ai.events.sqs import EventEnvelope, Received
from search.adapters.es.index import MESSAGES_ALIAS, EsIndex, MessageDoc, Tombstone
from search.adapters.postgres.store import DirtyMark, LedgerRow, LedgerWrite, SearchStore

log = logging.getLogger("search.indexer")

MESSAGE_EVENTS = {"message.created", "message.edited", "message.deleted"}


class ChannelLister(Protocol):
    async def list_channels(self, community_id: str) -> Any: ...


@dataclass(frozen=True)
class _MessageOp:
    received: Received
    write: LedgerWrite
    es_ops: list[dict[str, Any]]
    mark: DirtyMark | None


def _str(p: dict[str, Any], *keys: str) -> str | None:
    for k in keys:
        v = p.get(k)
        if v:
            return str(v)
    return None


class Indexer:
    def __init__(self, store: SearchStore, index: EsIndex, community: ChannelLister) -> None:
        self.store = store
        self.index = index
        self.community = community

    async def handle(self, batch: Sequence[Received]) -> set[str]:
        done: set[str] = set()
        seen = await self.store.seen_events(r.envelope.event_id for r in batch)
        pending: list[Received] = []
        for r in batch:
            if r.envelope.event_id in seen:
                done.add(r.message_id)
            else:
                pending.append(r)

        msg = [r for r in pending if r.envelope.event_type in MESSAGE_EVENTS]
        other = [r for r in pending if r.envelope.event_type not in MESSAGE_EVENTS]
        if msg:
            done |= await self._messages(msg)
        for r in other:
            try:
                if await self._other(r.envelope):
                    await self.store.apply([], [], [r.envelope.event_id])
                done.add(r.message_id)
            except Exception:
                log.exception(
                    "event failed", extra={"event_type": r.envelope.event_type, "event_id": r.envelope.event_id}
                )
        return done

    # ---- message events --------------------------------------------------
    def _decide(
        self, r: Received, ledger: dict[str, LedgerRow], current: dict[str, dict[str, Any]]
    ) -> _MessageOp | None:
        env = r.envelope
        p = env.payload
        mid = _str(p, "id")
        channel = _str(p, "channel_id") or env.channel_id
        community = _str(p, "community_id") or env.community_id
        if _str(p, "direct_conversation_id") or (mid and channel and not community):
            # 1:1 DMs (GL-ADR-031) are never indexed or given to AI: they have
            # no community, so no ACL and no index to hold them. Acked, not retried.
            return None
        if not mid or not channel or not community:
            # A pre-change message.edited without community_id cannot be routed.
            log.warning("message event missing routing ids", extra={"event_id": env.event_id})
            return None
        seq = int(p.get("seq") or 0)
        author = _str(p, "author_id")
        prev = ledger.get(mid)
        mark = DirtyMark(channel, community, seq) if seq else None

        if env.event_type == "message.deleted":
            w = LedgerWrite(
                mid, community, channel, author, seq, prev.content_revision if prev else 1, "TOMBSTONED", env.event_id
            )
            return _MessageOp(r, w, EsIndex.tombstone_ops(Tombstone(mid, community, channel, seq)), mark)

        rev = int(p.get("content_revision") or (1 if env.event_type == "message.created" else 0))
        if rev < 1:
            return None
        write = LedgerWrite(mid, community, channel, author, seq, rev, "ACTIVE", env.event_id)
        if prev is not None and (prev.status == "TOMBSTONED" or prev.content_revision > rev):
            return _MessageOp(r, write, [], None)  # stale: ledger guard keeps the newer state

        base = current.get(mid, {})
        body = p.get("body")
        created_at = (
            env.occurred_at if env.event_type == "message.created" else (base.get("created_at") or env.occurred_at)
        )
        doc = MessageDoc(
            message_id=mid,
            community_id=community,
            channel_id=channel,
            seq=seq or int(base.get("seq") or 0),
            author_id=author or base.get("author_id"),
            body=str(body or ""),
            created_at=str(created_at),
            content_revision=rev,
            thread_root_id=_str(p, "thread_root_id") or base.get("thread_root_id"),
            has_attachment=bool(p.get("attachment_ids"))
            if env.event_type == "message.created"
            else bool(base.get("has_attachment")),
        )
        ops = EsIndex.index_message_ops(doc)
        if body is None:
            # Edited while hidden by moderation: the body never travels. One
            # version below the revision's own, so the same revision can still
            # be indexed when a moderator shows the message again.
            ops[1]["status"] = "hidden"
            ops[0]["index"]["version"] = rev * 2 - 1
        return _MessageOp(r, write, ops, mark)

    async def _messages(self, batch: Sequence[Received]) -> set[str]:
        ids = [str(r.envelope.payload.get("id")) for r in batch if r.envelope.payload.get("id")]
        ledger = await self.store.ledger(ids)
        # Edits carry no created_at/thread/attachment flag: reuse what the index has.
        edits = {
            str(r.envelope.payload["id"]): str(r.envelope.payload.get("community_id") or r.envelope.community_id)
            for r in batch
            if r.envelope.event_type == "message.edited"
            and r.envelope.payload.get("id")
            and (r.envelope.payload.get("community_id") or r.envelope.community_id)
        }
        current = await self.index.get_messages(edits)
        decided: list[_MessageOp] = []
        done: set[str] = set()
        for r in batch:
            op = self._decide(r, ledger, current)
            if op is None:
                done.add(r.message_id)
            else:
                decided.append(op)

        es_ops: list[dict[str, Any]] = []
        owners: list[int] = []
        for i, op in enumerate(decided):
            es_ops.extend(op.es_ops)
            owners.extend([i] * (len(op.es_ops) // 2))
        ok = [True] * len(decided)
        if es_ops:
            results = await self.index.bulk(es_ops)
            for owner, success in zip(owners, results, strict=True):
                ok[owner] = ok[owner] and success
        applied = [op for op, good in zip(decided, ok, strict=True) if good]
        if applied:
            await self.store.apply(
                [op.write for op in applied],
                [op.mark for op in applied if op.mark is not None],
                [op.received.envelope.event_id for op in applied],
            )
        done |= {op.received.message_id for op in applied}
        if len(applied) < len(decided):
            log.warning("index writes failed", extra={"failed": len(decided) - len(applied)})
        return done

    # ---- other events ----------------------------------------------------
    async def _other(self, env: EventEnvelope) -> bool:
        """Returns True when the event changed state (recorded as processed)."""
        p = env.payload
        t = env.event_type
        community = _str(p, "community_id") or env.community_id
        if t == "message.moderated":
            # Hidden: search already drops it when it re-reads Messaging; its
            # conversation window is rebuilt without it. Shown again: the
            # message itself may be missing from the index, so read it back.
            channel = _str(p, "channel_id") or env.channel_id
            seq = int(p.get("seq") or 0)
            if not (community and channel and seq):
                return False
            await self.store.mark_dirty([DirtyMark(channel, community, seq, p.get("moderation_state") == "VISIBLE")])
            return True
        if t == "message.author_purged":
            channel = _str(p, "channel_id") or env.channel_id
            author = _str(p, "author_id")
            if not (community and channel and author):
                return False
            low = await self.store.tombstone_author(channel, author)
            await self.index.tombstone_by(community, {"channel_id": channel, "author_id": author})
            if low is not None:
                await self.store.mark_dirty([DirtyMark(channel, community, low)])
            return True
        if t == "channel.deleted":
            channel = _str(p, "channel_id") or env.channel_id
            if not (community and channel):
                return False
            await self.store.tombstone_channel(channel)
            await self.index.tombstone_by(community, {"channel_id": channel})
            await self.index.delete_by(self.index.chunks_alias, community, {"channel_id": channel})
            await self.store.delete_channel(channel)
            return True
        if t == "community.ai_settings_changed":
            if not community:
                return False
            enabled = bool(p.get("enabled"))
            disabled = {str(c) for c in p.get("disabled_channel_ids") or []}
            if not enabled:
                await self.index.delete_by(self.index.chunks_alias, community, {})
                await self.store.delete_community_chunks(community)
                return True
            # Drop chunks of opted-out channels; (re)build every other channel.
            for ch in disabled:
                await self.index.delete_by(self.index.chunks_alias, community, {"channel_id": ch})
            directory = await self.community.list_channels(community)
            marks = [
                DirtyMark(cid, community, 0)
                for cid, state in directory.channels
                if cid not in disabled and state != "DELETED"
            ]
            await self.store.mark_dirty(marks)
            return True
        if t == "community.deleting":
            if not community:
                return False
            await self.index.delete_by(MESSAGES_ALIAS, community, {})
            await self.index.delete_by(self.index.chunks_alias, community, {})
            await self.store.delete_community(community)
            return True
        if t == "identity.user.deleted":
            user = _str(p, "user_id")
            if user:
                await self.store.erase_user(user)
                return True
            return False
        return False
