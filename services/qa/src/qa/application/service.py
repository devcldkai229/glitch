"""API use cases (AI-3 §5). The actor is always the verified user; Community
decides permissions (fail closed), and a resource the actor cannot see is a
404, never a 403 that would confirm it exists.
"""

from __future__ import annotations

import base64
import binascii
import json
import logging
from dataclasses import dataclass
from datetime import UTC, datetime, timedelta
from typing import Any

from glitch_ai.clients.community import READ_NEED
from qa.adapters.postgres.store import Card, ChannelConfig, Stats, Store, Suggestion
from qa.application.answerer import publish_bot
from qa.application.curator import card_text
from qa.application.ports import Bot, Cards, Community, Llm, Messages, Realtime
from qa.domain.answer import MODES, NEGATIVE_FEEDBACK_REVIEW, OFF, SUGGEST, normalize_tags, public_safe
from qa.metrics import metrics

log = logging.getLogger("qa.service")

MAX_ANSWER_IDS = 20
MAX_STATS_DAYS = 92
CARD_PAGE_DEFAULT, CARD_PAGE_MAX = 20, 50
EDITABLE_STATUSES = ("DRAFT", "PUBLISHED", "ARCHIVED")
LIBRARY_STATUSES = ("PUBLISHED", "DRAFT", "NEEDS_REVIEW", "STALE", "ARCHIVED")


class NotFoundError(Exception):
    pass


class Forbidden(Exception):
    pass


class InvalidInput(Exception):
    pass


class AiDisabled(Exception):
    """The community has not enabled AI features (settings.ai)."""


class InvalidState(Exception):
    pass


class NotPublicSafe(Exception):
    """Promoting would reveal evidence from outside the question's channel (Q5)."""


@dataclass(frozen=True)
class ConfigView:
    config: ChannelConfig | None
    channel_id: str

    def to_json(self) -> dict[str, Any]:
        if self.config is None:
            return {
                "channel_id": self.channel_id,
                "mode": OFF,
                "min_confidence": 0.7,
                "public_delay_s": 120,
                "version": 0,
            }
        return self.config.to_json()


@dataclass(frozen=True)
class CardPage:
    items: list[Card]
    next_cursor: str | None


def encode_cursor(c: Card) -> str:
    raw = json.dumps([c.updated_at.isoformat(), c.id]).encode()
    return base64.urlsafe_b64encode(raw).decode().rstrip("=")


def decode_cursor(cursor: str) -> tuple[datetime, str]:
    try:
        pad = "=" * (-len(cursor) % 4)
        ts, cid = json.loads(base64.urlsafe_b64decode(cursor + pad))
        return datetime.fromisoformat(ts), str(cid)
    except (ValueError, TypeError, binascii.Error) as e:
        raise InvalidInput("cursor") from e


class QaService:
    def __init__(
        self,
        *,
        store: Store,
        community: Community,
        messages: Messages,
        bot: Bot,
        realtime: Realtime,
        cards: Cards,
        llm: Llm,
    ) -> None:
        self.store = store
        self.community = community
        self.messages = messages
        self.bot = bot
        self.realtime = realtime
        self.cards = cards
        self.llm = llm

    # -- permission helpers ------------------------------------------------------
    async def _readable_channel(self, user_id: str, channel_id: str) -> str:
        """community id of a community channel the user can read, else 404."""
        d = await self.community.check(user_id, channel_id, READ_NEED)
        if not d.allowed or not d.community_id:
            raise NotFoundError
        return d.community_id

    async def _channel_perm(self, user_id: str, channel_id: str, perm: str) -> bool:
        d = await self.community.check(user_id, channel_id, [perm])
        return d.allowed

    # -- #1 / #2 config ------------------------------------------------------------
    async def get_config(self, user_id: str, channel_id: str) -> ConfigView:
        await self._readable_channel(user_id, channel_id)
        if not await self._channel_perm(user_id, channel_id, "MANAGE_CHANNELS"):
            raise Forbidden
        return ConfigView(await self.store.get_config(channel_id), channel_id)

    async def put_config(
        self,
        user_id: str,
        channel_id: str,
        *,
        mode: str,
        min_confidence: float,
        public_delay_s: int,
        if_match: int | None,
    ) -> ChannelConfig:
        if mode not in MODES or not 0.3 <= min_confidence <= 0.99 or not 0 <= public_delay_s <= 3600:
            raise InvalidInput("config")
        community_id = await self._readable_channel(user_id, channel_id)
        if not await self._channel_perm(user_id, channel_id, "MANAGE_CHANNELS"):
            raise Forbidden
        if mode != OFF:
            directory = await self.community.list_channels(community_id)
            if not directory.ai_enabled or channel_id in directory.ai_disabled_channel_ids:
                raise AiDisabled
        start = 0
        if mode != OFF:
            start = (await self.messages.last_seqs([channel_id])).get(channel_id, 0)
        return await self.store.put_config(
            channel_id=channel_id,
            community_id=community_id,
            mode=mode,
            min_confidence=round(min_confidence, 2),
            public_delay_s=public_delay_s,
            updated_by=user_id,
            expected_version=if_match if if_match else None,
            start_seq=start,
        )

    # -- #3 suggestion for the asker -------------------------------------------------
    async def suggestion_for_message(self, user_id: str, message_id: str) -> Suggestion:
        """The asker's own card; any channel reader once it is a public reply."""
        s = await self.store.suggestion_for_message(message_id)
        if s is None or s.state == "RETRACTED":
            raise NotFoundError
        if s.asker_id != user_id and s.bot_message_id is None:
            raise NotFoundError
        await self._readable_channel(user_id, s.channel_id)  # access may have been lost since
        return s

    async def private_suggestions(self, user_id: str, channel_id: str) -> list[Suggestion]:
        """The caller's private cards in a channel from the last day (reload)."""
        await self._readable_channel(user_id, channel_id)
        since = datetime.now(UTC) - timedelta(days=1)
        return await self.store.private_suggestions(user_id, channel_id, since, limit=20)

    async def _suggestion_visible_to(self, user_id: str, suggestion_id: str) -> Suggestion:
        """The asker always; other channel readers only once it is public."""
        s = await self.store.get_suggestion(suggestion_id)
        if s is None:
            raise NotFoundError
        if s.asker_id != user_id and s.bot_message_id is None:
            raise NotFoundError
        await self._readable_channel(user_id, s.channel_id)
        return s

    # -- #4 feedback ---------------------------------------------------------------
    async def feedback(self, user_id: str, suggestion_id: str, verdict: str) -> None:
        if verdict not in ("HELPFUL", "NOT_HELPFUL", "WRONG"):
            raise InvalidInput("verdict")
        s = await self._suggestion_visible_to(user_id, suggestion_id)
        negatives = await self.store.record_feedback(s.id, user_id, verdict)
        metrics.feedback.labels(verdict).inc()
        if negatives >= NEGATIVE_FEEDBACK_REVIEW and s.card_ids:
            for cid in await self.store.set_cards_status(s.card_ids, "NEEDS_REVIEW", only_from=["PUBLISHED"]):
                await self._sync_status(cid, s.community_id, "NEEDS_REVIEW")

    async def _sync_status(self, card_id: str, community_id: str, status: str) -> None:
        try:
            await self.cards.set_status(card_id, community_id, status)
        except Exception:
            metrics.dependency_errors.labels("elasticsearch").inc()

    # -- #5 promote ------------------------------------------------------------------
    async def promote(self, user_id: str, suggestion_id: str) -> Suggestion:
        s = await self.store.get_suggestion(suggestion_id)
        if s is None or s.asker_id != user_id:
            raise NotFoundError
        await self._readable_channel(user_id, s.channel_id)
        if s.state == "RETRACTED" or s.mode != SUGGEST:
            raise InvalidState
        if s.bot_message_id:
            return s  # already public: idempotent
        cfg = await self.store.get_config(s.channel_id)
        if cfg is None or cfg.mode == OFF:
            raise InvalidState
        # Q5 again, for the public scope: the question's channel, or one every member can read.
        cards = await self.store.cards_by_ids(s.card_ids) if s.card_ids else {}
        sources = [e.get("channel_id") for e in s.evidence] + [c.channel_id for c in cards.values()]
        shared: frozenset[str] = frozenset()
        if any(src != s.channel_id for src in sources):
            shared = await self.community.member_channels(s.community_id)
        if not public_safe(s.channel_id, sources, shared):
            raise NotPublicSafe
        if any(c.status != "PUBLISHED" for c in cards.values()):
            raise NotPublicSafe
        out = await publish_bot(self.bot, self.store, self.realtime, s, state="PROMOTED")
        if out is None:
            raise InvalidState
        return out

    # -- #6 retract ------------------------------------------------------------------
    async def retract(self, user_id: str, suggestion_id: str) -> Suggestion:
        s = await self._suggestion_visible_to(user_id, suggestion_id)
        if s.asker_id != user_id and not await self._channel_perm(user_id, s.channel_id, "MANAGE_MESSAGES"):
            raise Forbidden
        if s.state == "RETRACTED":
            return s
        if s.bot_message_id:
            await self.bot.retract(s.channel_id, s.bot_message_id)
        out = await self.store.mark_retracted(s.id)
        if out is None:
            raise NotFoundError
        return out

    # -- #7 resolve ------------------------------------------------------------------
    async def resolve(self, user_id: str, message_id: str, answer_ids: list[str]) -> bool:
        if len(answer_ids) > MAX_ANSWER_IDS:
            raise InvalidInput("answer_message_ids")
        rows = await self.messages.batch_get([message_id, *answer_ids])
        q = rows.get(message_id)
        if q is None or not q.visible or not q.author_id:
            raise NotFoundError
        community_id = await self._readable_channel(user_id, q.channel_id)
        if q.author_id != user_id and not await self._channel_perm(user_id, q.channel_id, "MANAGE_THREADS"):
            raise Forbidden
        for a in answer_ids:
            r = rows.get(a)
            if r is None or not r.visible or r.channel_id != q.channel_id or a == message_id:
                raise InvalidInput("answer_message_ids")
        directory = await self.community.list_channels(community_id)
        if not directory.ai_enabled or q.channel_id in directory.ai_disabled_channel_ids:
            raise AiDisabled
        return await self.store.resolve(
            message_id=message_id,
            community_id=community_id,
            channel_id=q.channel_id,
            asker_id=q.author_id,
            seq=q.seq,
            answer_ids=list(dict.fromkeys(answer_ids)),
        )

    # -- #8 library ------------------------------------------------------------------
    async def list_cards(
        self,
        user_id: str,
        community_id: str,
        *,
        status: str | None,
        query: str | None,
        cursor: str | None,
        limit: int,
    ) -> CardPage:
        readable = await self.community.readable_channels(user_id, community_id)
        if not readable.channel_ids:
            raise NotFoundError  # not a member (or nothing readable)
        if status is not None and status not in LIBRARY_STATUSES:
            raise InvalidInput("status")
        statuses: tuple[str, ...] = (status,) if status else ("PUBLISHED",)
        if any(s != "PUBLISHED" for s in statuses):
            d = await self.community.community_check(user_id, community_id, ["MANAGE_MESSAGES"])
            if not d.allowed:
                raise Forbidden
        limit = max(1, min(limit or CARD_PAGE_DEFAULT, CARD_PAGE_MAX))
        q = (query or "").strip()[:100] or None
        items = await self.store.list_cards(
            community_id,
            channel_ids=sorted(readable.channel_ids),
            statuses=statuses,
            query=q,
            before=decode_cursor(cursor) if cursor else None,
            limit=limit + 1,
        )
        more = len(items) > limit
        items = items[:limit]
        return CardPage(items=items, next_cursor=encode_cursor(items[-1]) if more and items else None)

    # -- #9 patch card -----------------------------------------------------------------
    async def patch_card(
        self,
        user_id: str,
        card_id: str,
        *,
        if_match: int,
        title: str | None,
        answer_md: str | None,
        tags: list[str] | None,
        status: str | None,
    ) -> Card:
        if status is not None and status not in EDITABLE_STATUSES:
            raise InvalidInput("status")
        if title is not None and not 1 <= len(title.strip()) <= 200:
            raise InvalidInput("title")
        if answer_md is not None and not 1 <= len(answer_md.strip()) <= 4000:
            raise InvalidInput("answer_md")
        card = await self.store.get_card(card_id)
        if card is None:
            raise NotFoundError
        await self._readable_channel(user_id, card.channel_id)
        if not await self._channel_perm(user_id, card.channel_id, "MANAGE_MESSAGES"):
            raise Forbidden
        out = await self.store.patch_card(
            card_id,
            expected_version=if_match,
            title=title.strip() if title is not None else None,
            answer_md=answer_md.strip() if answer_md is not None else None,
            tags=normalize_tags(tags) if tags is not None else None,
            status=status,
        )
        await self._reindex(out, text_changed=title is not None or answer_md is not None)
        return out

    async def _reindex(self, card: Card, *, text_changed: bool) -> None:
        try:
            if text_changed:
                text = card_text(card.title, card.question_canonical, card.answer_md)
                vec = await self.llm.embed_document(text)
                await self.cards.upsert(
                    card_id=card.id,
                    community_id=card.community_id,
                    channel_id=card.channel_id,
                    status=card.status,
                    text=text,
                    embedding=vec,
                )
            else:
                await self.cards.set_status(card.id, card.community_id, card.status)
        except Exception:
            metrics.dependency_errors.labels("elasticsearch").inc()
            log.warning("card reindex failed")

    # -- #10 stats -----------------------------------------------------------------------
    async def stats(self, user_id: str, community_id: str, start: datetime | None, end: datetime | None) -> Stats:
        d = await self.community.community_check(user_id, community_id, ["MANAGE_COMMUNITY"])
        if d.member_status != "ACTIVE" and not d.is_owner:
            raise NotFoundError
        if not d.allowed:
            raise Forbidden
        end = end or datetime.now(UTC)
        start = start or end - timedelta(days=30)
        if start >= end or end - start > timedelta(days=MAX_STATS_DAYS):
            raise InvalidInput("range")
        return await self.store.stats(community_id, start, end)
