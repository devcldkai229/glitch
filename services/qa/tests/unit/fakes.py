"""In-memory fakes of every port the use cases call (no Docker, no network)."""

from __future__ import annotations

import uuid
from collections.abc import Sequence
from dataclasses import dataclass, field, replace
from datetime import UTC, datetime, timedelta
from typing import Any

from glitch_ai.clients.community import ChannelDecision, ChannelDirectory, CommunityDecision, ReadableChannels
from glitch_ai.clients.http import Unavailable
from glitch_ai.clients.messaging import MessageRow, RangePage
from qa.adapters.es.cards import CardHit
from qa.adapters.outbound.clients import BotRejected, Evidence, PostedBotMessage
from qa.adapters.postgres.store import (
    Card,
    ChannelConfig,
    CurationJob,
    NewSuggestion,
    Question,
    Suggestion,
    VersionConflict,
)
from qa.application.llm import LlmError
from qa.application.ports import LlmResult

NOW = datetime.now(UTC).replace(microsecond=0)  # services compare with the real clock


def uid() -> str:
    return str(uuid.uuid4())


def msg(
    channel_id: str,
    seq: int,
    body: str | None,
    *,
    author: str | None = None,
    kind: str = "USER",
    reply_to: str | None = None,
    thread_root: str | None = None,
    deleted: bool = False,
    mid: str | None = None,
) -> MessageRow:
    return MessageRow(
        id=mid or uid(),
        channel_id=channel_id,
        seq=seq,
        author_id=author or uid(),
        body=None if deleted else body,
        deleted=deleted,
        moderation_state="VISIBLE",
        created_at=NOW.isoformat(),
        kind=kind,
        reply_to_id=reply_to,
        thread_root_id=thread_root,
    )


class FakeMessages:
    def __init__(self) -> None:
        self.rows: dict[str, MessageRow] = {}
        self.fail = False

    def add(self, *rows: MessageRow) -> None:
        for r in rows:
            self.rows[r.id] = r

    async def batch_get(self, ids: Sequence[str]) -> dict[str, MessageRow]:
        if self.fail:
            raise Unavailable("messaging")
        return {i: self.rows[i] for i in ids if i in self.rows}

    async def range(
        self,
        channel_id: str,
        after_seq: int,
        *,
        before_seq: int | None = None,
        limit: int = 200,
        reactions: bool = False,
    ) -> RangePage:
        if self.fail:
            raise Unavailable("messaging")
        items = sorted(
            (r for r in self.rows.values() if r.channel_id == channel_id and r.seq > after_seq), key=lambda r: r.seq
        )
        page = items[:limit]
        return RangePage(items=page, next_after_seq=page[-1].seq if len(items) > limit else None)

    async def last_seqs(self, channel_ids: Sequence[str]) -> dict[str, int]:
        out: dict[str, int] = {}
        for r in self.rows.values():
            if r.channel_id in channel_ids:
                out[r.channel_id] = max(out.get(r.channel_id, 0), r.seq)
        return out


@dataclass
class FakeCommunity:
    """readable[user][community] = channel ids; perms[(user, channel)] = {perm}."""

    channel_community: dict[str, str] = field(default_factory=dict)
    readable: dict[str, dict[str, set[str]]] = field(default_factory=dict)
    perms: dict[tuple[str, str], set[str]] = field(default_factory=dict)
    community_perms: dict[tuple[str, str], set[str]] = field(default_factory=dict)
    ai_enabled: bool = True
    ai_disabled: set[str] = field(default_factory=set)
    shared: set[str] = field(default_factory=set)  # channels every member can read
    shared_later: set[str] | None = None  # what the second call answers, when set
    shared_calls: int = 0

    async def member_channels(self, community_id: str) -> frozenset[str]:
        self.shared_calls += 1
        if self.shared_calls > 1 and self.shared_later is not None:
            return frozenset(self.shared_later)
        return frozenset(self.shared)

    def grant_read(self, user: str, channel: str) -> None:
        community = self.channel_community[channel]
        self.readable.setdefault(user, {}).setdefault(community, set()).add(channel)

    async def readable_channels(self, user_id: str, community_id: str, need: Sequence[str] = ()) -> ReadableChannels:
        chans = frozenset(self.readable.get(user_id, {}).get(community_id, set()))
        return ReadableChannels(
            channel_ids=chans,
            policy_version=1,
            ttl_ms=1000,
            ai_enabled=self.ai_enabled,
            ai_disabled_channel_ids=frozenset(self.ai_disabled),
        )

    async def list_channels(self, community_id: str) -> ChannelDirectory:
        chans = tuple((c, "ACTIVE") for c, cm in self.channel_community.items() if cm == community_id)
        return ChannelDirectory(
            community_state="ACTIVE",
            channels=chans,
            ai_enabled=self.ai_enabled,
            ai_disabled_channel_ids=frozenset(self.ai_disabled),
        )

    async def check(self, user_id: str, channel_id: str, need: Sequence[str] = ()) -> ChannelDecision:
        community = self.channel_community.get(channel_id, "")
        can_read = channel_id in self.readable.get(user_id, {}).get(community, set())
        extra = [n for n in need if n not in ("VIEW_CHANNEL", "READ_HISTORY")]
        allowed = can_read and all(n in self.perms.get((user_id, channel_id), set()) for n in extra)
        return ChannelDecision(allowed=allowed, community_id=community, channel_type="TEXT")

    async def community_check(self, user_id: str, community_id: str, need: Sequence[str]) -> CommunityDecision:
        member = bool(self.readable.get(user_id, {}).get(community_id))
        have = self.community_perms.get((user_id, community_id), set())
        return CommunityDecision(
            allowed=member and all(n in have for n in need), is_owner=False, member_status="ACTIVE" if member else ""
        )


class FakeRetriever:
    def __init__(self) -> None:
        self.evidence: list[Evidence] = []
        self.calls: list[dict[str, Any]] = []
        self.fail = False

    async def retrieve(
        self, user_id: str, community_id: str, query: str, *, channel_ids: list[str], k: int = 6
    ) -> list[Evidence]:
        self.calls.append({"user_id": user_id, "channel_ids": list(channel_ids)})
        if self.fail:
            raise Unavailable("search")
        return [e for e in self.evidence if e.channel_id in channel_ids][:k]


class FakeCards:
    def __init__(self) -> None:
        self.docs: dict[str, dict[str, Any]] = {}
        self.hits: list[CardHit] = []
        self.searches: list[dict[str, Any]] = []

    async def search(
        self,
        *,
        community_id: str,
        channel_ids: Sequence[str],
        vector: list[float] | None,
        text: str,
        k: int = 3,
        statuses: Sequence[str] = ("PUBLISHED",),
    ) -> list[CardHit]:
        self.searches.append({"channel_ids": list(channel_ids), "statuses": list(statuses)})
        return self.hits[:k]

    async def upsert(
        self,
        *,
        card_id: str,
        community_id: str,
        channel_id: str,
        status: str,
        text: str,
        embedding: list[float] | None,
    ) -> None:
        self.docs[card_id] = {"status": status, "channel_id": channel_id, "text": text}

    async def set_status(self, card_id: str, community_id: str, status: str) -> None:
        if card_id in self.docs:
            self.docs[card_id]["status"] = status


class FakeLlm:
    def __init__(self) -> None:
        self.responses: dict[str, list[dict[str, Any]]] = {}
        self.calls: list[tuple[str, str]] = []
        self.fail = False

    def respond(self, task: str, parsed: dict[str, Any]) -> None:
        self.responses.setdefault(task, []).append(parsed)

    async def json(self, task: str, *, system: str, user: str, schema: dict[str, Any]) -> LlmResult:
        self.calls.append((task, user))
        if self.fail or not self.responses.get(task):
            raise LlmError(task)
        parsed = self.responses[task].pop(0) if len(self.responses[task]) > 1 else self.responses[task][0]
        return LlmResult(parsed=parsed, provider="fake", model_id="fake", input_tokens=10, output_tokens=5)

    async def embed_query(self, text: str) -> list[float] | None:
        return [0.1, 0.2]

    async def embed_document(self, text: str) -> list[float] | None:
        return [0.1, 0.2]


class FakeBot:
    def __init__(self) -> None:
        self.posts: dict[str, dict[str, str]] = {}  # client_message_id -> body
        self.retracted: list[str] = []
        self.reject = False

    async def post(self, *, channel_id: str, reply_to_id: str, client_message_id: str, body: str) -> PostedBotMessage:
        if self.reject:
            raise BotRejected("404")
        if client_message_id in self.posts:
            return PostedBotMessage(id=self.posts[client_message_id]["id"], replayed=True)
        mid = uid()
        self.posts[client_message_id] = {"id": mid, "channel_id": channel_id, "reply_to": reply_to_id, "body": body}
        return PostedBotMessage(id=mid, replayed=False)

    async def retract(self, channel_id: str, message_id: str) -> bool:
        self.retracted.append(message_id)
        return True


class FakeRealtime:
    def __init__(self) -> None:
        self.sent: list[tuple[str, dict[str, Any]]] = []

    async def suggestion(self, asker_id: str, channel_id: str, community_id: str, payload: dict[str, Any]) -> None:
        self.sent.append((asker_id, payload))


class FakeStore:
    """The subset of qa.adapters.postgres.store.Store the use cases call."""

    def __init__(self) -> None:
        self.configs: dict[str, ChannelConfig] = {}
        self.cursor: dict[str, int] = {}
        self.questions: dict[str, Question] = {}
        self.reasons: dict[str, str | None] = {}
        self.suggestions: dict[str, Suggestion] = {}
        self.feedback: dict[tuple[str, str], str] = {}
        self.cards: dict[str, Card] = {}
        self.jobs: dict[str, CurationJob] = {}
        self.job_state: dict[str, tuple[str, str | None, str | None]] = {}

    # configs
    def set_config(
        self, channel_id: str, community_id: str, mode: str, *, delay: int = 0, min_conf: float = 0.7
    ) -> None:
        self.configs[channel_id] = ChannelConfig(channel_id, community_id, mode, min_conf, delay, uid(), NOW, 1)

    async def get_config(self, channel_id: str) -> ChannelConfig | None:
        return self.configs.get(channel_id)

    async def active_configs(self, limit: int = 2000) -> list[ChannelConfig]:
        return [c for c in self.configs.values() if c.mode != "OFF"]

    async def put_config(self, **kw: Any) -> ChannelConfig:
        cur = self.configs.get(kw["channel_id"])
        if (kw["expected_version"] is None) != (cur is None) or (cur and cur.version != kw["expected_version"]):
            raise VersionConflict
        cfg = ChannelConfig(
            kw["channel_id"],
            kw["community_id"],
            kw["mode"],
            kw["min_confidence"],
            kw["public_delay_s"],
            kw["updated_by"],
            NOW,
            (cur.version + 1) if cur else 1,
        )
        self.configs[cfg.channel_id] = cfg
        if cfg.mode != "OFF":
            self.cursor[cfg.channel_id] = max(self.cursor.get(cfg.channel_id, 0), kw["start_seq"])
        return cfg

    async def cursors(self, channel_ids: Sequence[str]) -> dict[str, int]:
        return {c: self.cursor[c] for c in channel_ids if c in self.cursor}

    async def advance_cursor(self, channel_id: str, seq: int) -> None:
        self.cursor[channel_id] = max(self.cursor.get(channel_id, 0), seq)

    # questions
    async def insert_question(self, **kw: Any) -> bool:
        if kw["message_id"] in self.questions:
            return False
        self.questions[kw["message_id"]] = Question(
            message_id=kw["message_id"],
            community_id=kw["community_id"],
            channel_id=kw["channel_id"],
            asker_id=kw["asker_id"],
            seq=kw["seq"],
            mode=kw["mode"],
            detect_score=kw["score"],
            state="DETECTED",
            attempts=0,
            due_at=NOW + timedelta(seconds=kw["delay_s"]),
            created_at=NOW,
        )
        return True

    async def get_question(self, message_id: str) -> Question | None:
        return self.questions.get(message_id)

    async def claim_due(self, *, limit: int = 20, lease_s: int = 120) -> list[Question]:
        out = []
        for q in list(self.questions.values()):
            if q.state == "DETECTED":
                nq = replace(q, state="ANSWERING", attempts=q.attempts + 1)
                self.questions[q.message_id] = nq
                out.append(nq)
        return out[:limit]

    async def finish_question(self, message_id: str, state: str, reason: str | None = None) -> None:
        q = self.questions[message_id]
        if q.state == "ANSWERING":
            self.questions[message_id] = replace(q, state=state)
            self.reasons[message_id] = reason

    async def retry_question(self, message_id: str, backoff_s: int) -> None:
        q = self.questions[message_id]
        self.questions[message_id] = replace(q, state="DETECTED")

    async def save_suggestion(self, s: NewSuggestion) -> Suggestion | None:
        if any(x.message_id == s.message_id for x in self.suggestions.values()):
            return None
        sug = Suggestion(
            id=s.id,
            message_id=s.message_id,
            community_id=s.community_id,
            channel_id=s.channel_id,
            asker_id=s.asker_id,
            mode=s.mode,
            answer_md=s.answer_md,
            confidence=s.confidence,
            evidence=s.evidence,
            card_ids=s.card_ids,
            bot_message_id=None,
            state="DELIVERED",
            created_at=NOW,
            version=1,
        )
        self.suggestions[s.id] = sug
        q = self.questions[s.message_id]
        self.questions[s.message_id] = replace(q, state="SUGGESTED")
        return sug

    # suggestions
    async def get_suggestion(self, suggestion_id: str) -> Suggestion | None:
        return self.suggestions.get(suggestion_id)

    async def private_suggestions(
        self, asker_id: str, channel_id: str, since: datetime, limit: int = 20
    ) -> list[Suggestion]:
        rows = [
            s
            for s in self.suggestions.values()
            if s.asker_id == asker_id
            and s.channel_id == channel_id
            and s.created_at > since
            and s.state == "DELIVERED"
            and s.bot_message_id is None
        ]
        return sorted(rows, key=lambda s: s.created_at, reverse=True)[:limit]

    async def suggestion_for_message(self, message_id: str) -> Suggestion | None:
        return next((s for s in self.suggestions.values() if s.message_id == message_id), None)

    async def mark_published(self, suggestion_id: str, bot_message_id: str, state: str) -> Suggestion | None:
        s = self.suggestions[suggestion_id]
        if s.state == "RETRACTED" or (s.bot_message_id and s.bot_message_id != bot_message_id):
            return None
        self.suggestions[suggestion_id] = replace(s, bot_message_id=bot_message_id, state=state)
        return self.suggestions[suggestion_id]

    async def mark_retracted(self, suggestion_id: str) -> Suggestion | None:
        s = self.suggestions.get(suggestion_id)
        if s is None:
            return None
        self.suggestions[suggestion_id] = replace(s, state="RETRACTED")
        return self.suggestions[suggestion_id]

    async def record_feedback(self, suggestion_id: str, user_id: str, verdict: str) -> int:
        self.feedback[(suggestion_id, user_id)] = verdict
        return sum(1 for (sid, _), v in self.feedback.items() if sid == suggestion_id and v != "HELPFUL")

    # resolve / curation
    async def resolve(self, **kw: Any) -> bool:
        if kw["message_id"] in self.jobs:
            return False
        self.jobs[kw["message_id"]] = CurationJob(
            message_id=kw["message_id"],
            community_id=kw["community_id"],
            channel_id=kw["channel_id"],
            answer_ids=list(kw["answer_ids"]),
            attempts=0,
        )
        return True

    async def claim_curation(self, *, limit: int = 5, lease_s: int = 300) -> list[CurationJob]:
        out = [replace(j, attempts=j.attempts + 1) for m, j in self.jobs.items() if m not in self.job_state]
        return out[:limit]

    async def finish_curation(
        self, message_id: str, *, state: str, card_id: str | None = None, error: str | None = None
    ) -> None:
        self.job_state[message_id] = (state, card_id, error)

    async def release_curation(self, message_id: str, error: str) -> None:
        self.job_state.pop(message_id, None)

    # cards
    def add_card(self, community_id: str, channel_id: str, *, status: str = "PUBLISHED", sources: list[str]) -> Card:
        c = Card(
            id=uid(),
            community_id=community_id,
            channel_id=channel_id,
            title="Port 5432 busy",
            question_canonical="Docker Postgres port 5432 in use",
            answer_md="Map 5433:5432",
            tags=["docker"],
            source_message_ids=sources,
            status=status,
            confidence=0.9,
            origin="AI",
            revision=1,
            created_at=NOW,
            updated_at=NOW,
            version=1,
        )
        self.cards[c.id] = c
        return c

    async def insert_card(self, **kw: Any) -> Card:
        c = Card(
            id=kw["card_id"],
            community_id=kw["community_id"],
            channel_id=kw["channel_id"],
            title=kw["title"],
            question_canonical=kw["question"],
            answer_md=kw["answer_md"],
            tags=kw["tags"],
            source_message_ids=kw["sources"],
            status=kw["status"],
            confidence=kw["confidence"],
            origin=kw["origin"],
            revision=1,
            created_at=NOW,
            updated_at=NOW,
            version=1,
        )
        self.cards[c.id] = c
        return c

    async def merge_card(self, card_id: str, **kw: Any) -> Card | None:
        c = self.cards.get(card_id)
        if c is None:
            return None
        nc = replace(
            c,
            answer_md=kw["answer_md"],
            source_message_ids=sorted(set(c.source_message_ids) | set(kw["sources"])),
            revision=c.revision + 1,
            status=c.status if c.status == "ARCHIVED" else kw["status"],
        )
        self.cards[card_id] = nc
        return nc

    async def get_card(self, card_id: str) -> Card | None:
        return self.cards.get(card_id)

    async def cards_by_ids(self, ids: Sequence[str]) -> dict[str, Card]:
        return {i: self.cards[i] for i in ids if i in self.cards}

    async def patch_card(self, card_id: str, *, expected_version: int, **kw: Any) -> Card:
        c = self.cards[card_id]
        if c.version != expected_version:
            raise VersionConflict
        changes = {k: v for k, v in kw.items() if v is not None}
        nc = replace(c, **changes, version=c.version + 1)
        self.cards[card_id] = nc
        return nc

    async def set_cards_status(self, card_ids: Sequence[str], status: str, *, only_from: Sequence[str]) -> list[str]:
        out = []
        for cid in card_ids:
            c = self.cards.get(cid)
            if c and c.status in only_from:
                self.cards[cid] = replace(c, status=status)
                out.append(cid)
        return out

    async def list_cards(self, community_id: str, **kw: Any) -> list[Card]:
        items = [
            c
            for c in self.cards.values()
            if c.community_id == community_id and c.channel_id in kw["channel_ids"] and c.status in kw["statuses"]
        ]
        return items[: kw["limit"]]
