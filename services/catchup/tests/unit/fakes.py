"""In-memory fakes of the Catch-up ports (no network, no database)."""

from __future__ import annotations

import uuid
from collections.abc import Sequence
from dataclasses import dataclass, field, replace
from datetime import UTC, date, datetime, time, timedelta
from typing import Any

from catchup.adapters.outbound.clients import ReadState
from catchup.adapters.postgres.store import DailyRun, DigestRow, Segment, Settings, VersionConflict, default_settings
from catchup.application.llm import LlmError
from catchup.application.ports import LlmResult
from glitch_ai.clients.community import ChannelDecision, ChannelDirectory, ReadableChannels
from glitch_ai.clients.messaging import MessageRow, RangePage


def uid() -> str:
    return str(uuid.uuid4())


def now() -> datetime:
    return datetime.now(UTC)


def msg(channel: str, seq: int, body: str | None, author: str | None = None, **kw: Any) -> MessageRow:
    return MessageRow(
        id=kw.pop("id", uid()),
        channel_id=channel,
        seq=seq,
        author_id=author or uid(),
        body=body,
        deleted=body is None,
        moderation_state="VISIBLE",
        created_at=now().isoformat(),
        kind="USER",
        **kw,
    )


class FakeMessages:
    def __init__(self) -> None:
        self.rows: dict[str, list[MessageRow]] = {}
        self.range_calls = 0

    def add(self, *rows: MessageRow) -> None:
        for r in rows:
            self.rows.setdefault(r.channel_id, []).append(r)

    def delete(self, message_id: str) -> None:
        for ch, rows in self.rows.items():
            self.rows[ch] = [replace(r, body=None, deleted=True) if r.id == message_id else r for r in rows]

    def last_seq(self, channel: str) -> int:
        return max((r.seq for r in self.rows.get(channel, [])), default=0)

    async def batch_get(self, ids: Sequence[str]) -> dict[str, MessageRow]:
        out = {}
        for rows in self.rows.values():
            for r in rows:
                if r.id in ids:
                    out[r.id] = r
        return out

    async def range(
        self,
        channel_id: str,
        after_seq: int,
        *,
        before_seq: int | None = None,
        limit: int = 200,
        reactions: bool = False,
    ) -> RangePage:
        self.range_calls += 1
        items = [
            r
            for r in sorted(self.rows.get(channel_id, []), key=lambda r: r.seq)
            if r.seq > after_seq and (before_seq is None or r.seq < before_seq)
        ][:limit]
        return RangePage(items=items, next_after_seq=None)

    async def last_seqs(self, channel_ids: Sequence[str]) -> dict[str, int]:
        return {c: self.last_seq(c) for c in channel_ids if self.last_seq(c)}


class FakeCursors:
    def __init__(self, messages: FakeMessages) -> None:
        self.messages = messages
        self.read: dict[tuple[str, str], int] = {}

    async def read_states(self, user_id: str, channel_ids: Sequence[str]) -> list[ReadState]:
        return [ReadState(c, self.messages.last_seq(c), self.read.get((user_id, c), 0)) for c in channel_ids]


@dataclass
class FakeCommunity:
    readable: dict[tuple[str, str], set[str]] = field(default_factory=dict)  # (user, community) -> channels
    ai_enabled: bool = True
    disabled: set[str] = field(default_factory=set)
    announcements: set[str] = field(default_factory=set)
    channels: dict[str, list[str]] = field(default_factory=dict)  # community -> channels

    async def readable_channels(self, user_id: str, community_id: str, need: Sequence[str] = ()) -> ReadableChannels:
        return ReadableChannels(
            channel_ids=frozenset(self.readable.get((user_id, community_id), set())),
            policy_version=1,
            ttl_ms=1000,
            ai_enabled=self.ai_enabled,
            ai_disabled_channel_ids=frozenset(self.disabled),
        )

    async def list_channels(self, community_id: str) -> ChannelDirectory:
        return ChannelDirectory(
            community_state="ACTIVE",
            channels=tuple((c, "ACTIVE") for c in self.channels.get(community_id, [])),
            ai_enabled=self.ai_enabled,
            ai_disabled_channel_ids=frozenset(self.disabled),
        )

    async def check(self, user_id: str, channel_id: str, need: Sequence[str] = ()) -> ChannelDecision:
        allowed = any(channel_id in chans for (u, _), chans in self.readable.items() if u == user_id)
        kind = "ANNOUNCEMENT" if channel_id in self.announcements else "TEXT"
        return ChannelDecision(allowed=allowed, community_id="c", channel_type=kind)


class FakeLlm:
    """Segment: one item per message ref given (up to 3). Compose: one
    highlight per item, plus an unknown ref the service must drop."""

    def __init__(self) -> None:
        self.calls: dict[str, int] = {}
        self.fail: set[str] = set()

    async def json(self, task: str, *, system: str, user: str, schema: dict[str, Any]) -> LlmResult:
        self.calls[task] = self.calls.get(task, 0) + 1
        if task in self.fail:
            raise LlmError(task)
        refs = [tok.strip("[]") for tok in user.split() if tok.startswith("[") and tok.endswith("]")]
        if task == "catchup.segment":
            items = [{"kind": "decision", "text": f"Point {r}", "refs": [r]} for r in refs[:3]]
            parsed: dict[str, Any] = {"quiet": not items, "items": items}
        else:
            parsed = {
                "highlights": [{"title": f"H {r}", "why": "matters", "refs": [r]} for r in refs[:3]]
                + [{"title": "made up", "refs": ["S99"]}],
                "for_you": [],
                "channels": [{"channel_id": "ignored", "bullets": [{"text": f"B {r}", "refs": [r]} for r in refs]}],
            }
        return LlmResult(parsed=parsed, provider="fake", model_id="fake-1", input_tokens=10, output_tokens=5)


class FakeEvents:
    def __init__(self) -> None:
        self.enabled = True
        self.published: list[dict[str, Any]] = []

    async def publish(self, **kwargs: Any) -> None:
        self.published.append(kwargs)


class FakeStore:
    """The subset of catchup.adapters.postgres.store.Store the use cases call."""

    def __init__(self) -> None:
        self.segs: dict[tuple[str, int, str], Segment] = {}
        self.digests: dict[str, tuple[DigestRow, bytes]] = {}
        self.settings: dict[str, Settings] = {}
        self.opens: dict[tuple[str, str], datetime] = {}
        self.runs: dict[tuple[str, date], DailyRun] = {}
        self.outbox: list[dict[str, Any]] = []
        self.feedback: dict[tuple[str, str], tuple[int, str | None]] = {}
        self.purged: list[str] = []

    async def segments(self, channel_id: str, numbers: Sequence[int], prompt_version: str) -> dict[int, Segment]:
        return {
            n: s
            for n in numbers
            if (s := self.segs.get((channel_id, n, prompt_version))) is not None and s.expires_at > now()
        }

    async def missing_closed(self, channel_id: str, numbers: Sequence[int], prompt_version: str) -> list[int]:
        have = await self.segments(channel_id, numbers, prompt_version)
        return [n for n in numbers if n not in have or not have[n].is_closed]

    async def put_segment(self, **kw: Any) -> None:
        key = (kw["channel_id"], kw["segment_no"], kw["prompt_version"])
        cur = self.segs.get(key)
        if cur is not None and cur.is_closed and cur.expires_at > now():
            return
        self.segs[key] = Segment(
            channel_id=kw["channel_id"],
            segment_no=kw["segment_no"],
            community_id=kw["community_id"],
            seq_from=kw["seq_from"],
            seq_to=kw["seq_to"],
            is_closed=kw["is_closed"],
            summary=kw["summary"],
            meta=kw["meta"],
            source_hash=kw["source_hash"],
            model_id=kw["model_id"],
            expires_at=now() + timedelta(seconds=kw["ttl_s"]),
        )

    async def cached_digest(self, user_id: str, community_id: str, kind: str, rhash: bytes) -> DigestRow | None:
        for d, h in self.digests.values():
            if (d.user_id, d.community_id, d.kind, h) == (user_id, community_id, kind, rhash):
                return d
        return None

    async def save_digest(self, **kw: Any) -> DigestRow:
        cur = await self.cached_digest(kw["user_id"], kw["community_id"], kw["kind"], kw["rhash"])
        row = DigestRow(
            id=cur.id if cur else kw["digest_id"],
            user_id=kw["user_id"],
            community_id=kw["community_id"],
            kind=kw["kind"],
            payload=kw["payload"],
            created_at=now(),
            expires_at=now() + timedelta(seconds=kw["ttl_s"]),
        )
        self.digests[row.id] = (row, kw["rhash"])
        return row

    async def get_digest(self, digest_id: str) -> DigestRow | None:
        got = self.digests.get(digest_id)
        return got[0] if got else None

    async def digests_by_ids(self, ids: Sequence[str]) -> list[DigestRow]:
        return [self.digests[i][0] for i in ids if i in self.digests]

    async def record_feedback(self, digest_id: str, user_id: str, rating: int, reason: str | None) -> None:
        self.feedback[(digest_id, user_id)] = (rating, reason)

    async def get_settings(self, user_id: str) -> Settings:
        return self.settings.get(user_id) or default_settings(user_id)

    async def put_settings(
        self,
        user_id: str,
        *,
        daily_enabled: bool,
        delivery_local_time: time,
        timezone: str,
        language: str,
        expected_version: int | None,
    ) -> Settings:
        cur = self.settings.get(user_id)
        version = cur.version if cur else 0
        if expected_version is not None and expected_version != version:
            raise VersionConflict
        s = Settings(user_id, daily_enabled, delivery_local_time, timezone, language, None, version + 1)
        self.settings[user_id] = s
        return s

    async def touch_open(self, user_id: str, community_ids: Sequence[str]) -> None:
        for c in community_ids:
            self.opens[(user_id, c)] = now()

    async def user_communities(self, user_id: str, *, days: int = 30, limit: int = 20) -> list[str]:
        return [c for (u, c) in self.opens if u == user_id][:limit]

    async def recent_communities(self, *, days: int = 7, limit: int = 200) -> list[str]:
        return list(dict.fromkeys(c for (_, c) in self.opens))[:limit]

    async def purge_community(self, community_id: str) -> int:
        self.purged.append(community_id)
        return 0

    async def finish_daily(
        self, run: DailyRun, state: str, digest_ids: Sequence[str] = (), event: dict[str, Any] | None = None
    ) -> None:
        self.runs[(run.user_id, run.local_date)] = replace(run, state=state, digest_ids=list(digest_ids))
        if event is not None:
            self.outbox.append(event)

    async def release_daily(self, run: DailyRun) -> None:
        self.runs[(run.user_id, run.local_date)] = run

    async def daily_run(self, user_id: str, local_date: date) -> DailyRun | None:
        return self.runs.get((user_id, local_date))

    async def schedule_daily(self) -> int:
        return 0

    async def claim_daily(self) -> list[DailyRun]:
        return [r for r in self.runs.values() if r.state == "PENDING"]
