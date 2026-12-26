"""Conversation planner: message budgets → timed session plans with eligible speakers.

A session is a run of messages in one channel (or one thread). Speakers must
be ACTIVE members who hold SEND (or SEND_IN_THREADS) in that channel at the
session time, evaluated with the ported Community evaluator.
"""

from __future__ import annotations

import bisect
import math
from collections.abc import Iterator
from dataclasses import asdict, dataclass, field
from datetime import datetime, timedelta
from pathlib import Path
from typing import Any
from zoneinfo import ZoneInfo

from . import lexicon as lx
from . import perm
from .core import Profile, load_json, rng
from .shards import ShardWriter, read_rows
from .world import Channel, Community, Membership, World, _iso, _ts

INTENT_PCT = {
    "casual_life": 40,
    "discussion": 25,
    "sharing": 12,
    "qa": 10,
    "planning": 5,
    "announcement": 3,
    "short": 5,
}
SIZE_MIX = [((2, 4), 0.30), ((5, 10), 0.38), ((11, 25), 0.24), ((26, 60), 0.08)]
# Local-hour activity profile (0..23): lunch bump, evening peak 20–23h, quiet 2–6h.
HOUR_W = [3, 1.5, 0.6, 0.3, 0.3, 0.5, 1.2, 2.5, 3.5, 4, 4, 4.5, 6.5, 5.5, 4, 4, 4.5, 5, 6, 7, 9.5, 10, 9, 6]
THREAD_SHARE = 0.18


@dataclass
class Speaker:
    letter: str
    user_idx: int
    membership_id: str


@dataclass
class SessionPlan:
    id: str
    channel_id: str
    community_idx: int
    start: str
    n_turns: int
    intent: str
    lang: str
    topic_seed: str
    speakers: list[dict[str, Any]]
    fact_id: str | None = None
    thread_anchor: str | None = None  # session id whose first message is the thread root
    order: int = 0
    tags: list[str] = field(default_factory=list)


class Eligibility:
    """Who may post in a channel at time t (membership window + evaluator)."""

    def __init__(self, w: World) -> None:
        self.w = w
        self.by_comm: dict[int, list[Membership]] = {}
        for m in w.memberships:
            if m.joined_at and m.status in ("ACTIVE", "LEFT", "KICKED", "BANNED"):
                self.by_comm.setdefault(m.community_idx, []).append(m)
        for ms in self.by_comm.values():
            ms.sort(key=lambda m: m.joined_at or "")
        self._joined: dict[int, list[str]] = {k: [m.joined_at or "" for m in v] for k, v in self.by_comm.items()}
        self._cache: dict[tuple[str, str, frozenset[str]], int] = {}

    def bits(self, c: Community, ch: Channel, m: Membership, t: datetime) -> int:
        roles_active = frozenset(
            g["role_id"]
            for g in m.grants
            if _ts(g["granted_at"]) <= t and (g["expires_at"] is None or _ts(g["expires_at"]) > t)
        )
        key = (ch.id, m.id, roles_active)
        if key not in self._cache:
            u = self.w.users[m.user_idx]
            roles = [
                perm.Role(r.id, r.allow, r.deny, r.is_default) for r in c.roles if r.is_default or r.id in roles_active
            ]
            ov = [perm.Override(o["principal_type"], o["principal_id"], o["allow"], o["deny"]) for o in ch.overrides]
            inp = perm.EffectiveInput(
                owner_user_id=self.w.users[c.owner_idx].id,
                user_id=u.id,
                membership_id=m.id,
                member_status="ACTIVE",
                community_id=c.id,
                community_state="ACTIVE",
                roles=roles,
                now=t,
                channel=perm.ChannelEval(ch.id, c.id, ch.visibility, "ACTIVE", ch.channel_type),
                overrides=ov,
            )
            bits, ok = perm.evaluate(inp)
            self._cache[key] = bits if ok else 0
        bits = self._cache[key]
        if m.muted_until and _ts(m.muted_until) > t:
            bits &= ~perm.MUTE_STRIP
        return bits

    def posters(self, c: Community, ch: Channel, t: datetime, need: int) -> list[Membership]:
        ms = self.by_comm.get(c.idx, [])
        k = bisect.bisect_right(self._joined.get(c.idx, []), _iso(t))
        out = []
        for m in ms[:k]:
            if m.left_at and _ts(m.left_at) <= t:
                continue
            if self.w.users[m.user_idx].activity <= 0 and m.user_idx != c.owner_idx:
                continue
            if perm.has(self.bits(c, ch, m, t), need):
                out.append(m)
        return out


def _session_sizes(r: Any, budget: int) -> list[int]:
    sizes: list[int] = []
    left = budget
    while left > 0:
        (lo, hi), _ = r.choices(SIZE_MIX, weights=[x[1] for x in SIZE_MIX], k=1)[0]
        n = min(left, r.randint(lo, hi))
        if left - n == 1:
            n += 1
        sizes.append(n)
        left -= n
    return sizes


def _sample_time(r: Any, lo: datetime, hi: datetime, tz: str) -> datetime:
    """Growth-weighted day (recent busier) then a local hour from the activity profile."""
    span = (hi - lo).total_seconds()
    if span <= 3600:
        return lo + timedelta(seconds=r.uniform(0, max(1.0, span)))
    for _ in range(6):
        x = math.sqrt(r.random()) if r.random() < 0.7 else r.random()  # density rising with time
        day = lo + timedelta(seconds=span * x)
        local = day.astimezone(ZoneInfo(tz))
        hour = r.choices(range(24), weights=HOUR_W, k=1)[0]
        cand = local.replace(hour=hour, minute=r.randint(0, 59), second=r.randint(0, 59), microsecond=0)
        # Weekend shift: a bit more daytime chat on Sat/Sun.
        if cand.weekday() >= 5 and 9 <= hour <= 17 and r.random() < 0.3:
            cand = cand.replace(hour=min(23, hour + 1))
        ts = cand.astimezone(lo.tzinfo)
        if lo <= ts <= hi:
            return ts
    return lo + timedelta(seconds=r.uniform(0, span))


def plan_sessions(w: World, out: Path) -> dict[str, Any]:
    p: Profile = w.p
    elig = Eligibility(w)
    topics = {t["topic_key_proposed"]: t for t in load_json("corpus/topics/catalog.json")["topics"]}
    facts_by_channel: dict[str, list[Any]] = {}
    for f in w.facts:
        facts_by_channel.setdefault(f.channel_id, []).append(f)
    stats = {"sessions": 0, "turns": 0, "skipped_no_speaker": 0, "thread_sessions": 0, "facts_placed": 0}
    letters = "abcdefgh"
    d = out / "plan"
    with ShardWriter(d, "sessions") as wr:
        for ch in sorted(w.channels.values(), key=lambda x: x.id):
            if ch.budget <= 0:
                continue
            c = w.communities[ch.community_idx]
            r = rng(p.seed, "sessions", ch.id)
            lo = max(_ts(ch.created_at), _ts(c.created_at), p.start)
            hi_s = ch.archived_at or c.archived_at or c.deleted_at
            hi = _ts(hi_s) if hi_s else p.as_of - timedelta(minutes=5)
            if c.state == "DELETING":
                hi = min(hi, p.as_of - timedelta(days=2))
            if hi <= lo:
                continue
            sizes = _session_sizes(r, ch.budget)
            times = sorted(_sample_time(r, lo, hi, c.tz) for _ in sizes)
            ch_facts = sorted(facts_by_channel.get(ch.id, []), key=lambda f: f.effective_at)
            anchors: list[str] = []
            topic_pack = topics.get(c.topic, {})
            vi = c.lang in ("vi", "bilingual")
            for k, (n, t) in enumerate(zip(sizes, times, strict=True)):
                is_thread = bool(anchors) and ch.channel_type == "TEXT" and r.random() < THREAD_SHARE
                need = perm.SEND_IN_THREADS if is_thread else perm.SEND_MESSAGES
                pool = elig.posters(c, ch, t, need)
                if not pool:
                    stats["skipped_no_speaker"] += 1
                    continue
                if ch.channel_type == "ANNOUNCEMENT":
                    intent = "announcement"
                    n = min(n, 2)  # noqa: PLW2901 - frozen while M generates (session ids)
                else:
                    intent = r.choices(list(INTENT_PCT), weights=list(INTENT_PCT.values()), k=1)[0]
                    if intent == "announcement" and r.random() < 0.7:
                        intent = "planning"
                n_sp = (
                    1 if n <= 2 and r.random() < 0.4 else min(len(pool), max(1, min(8, int(r.triangular(1, 8, 2.5)))))
                )
                weights = [w.users[m.user_idx].activity + (0.4 if m.user_idx == c.owner_idx else 0) for m in pool]
                chosen: list[Membership] = []
                for _ in range(n_sp * 3):
                    if len(chosen) >= n_sp:
                        break
                    m = r.choices(pool, weights=weights, k=1)[0]
                    if m not in chosen:
                        chosen.append(m)
                if c.lang == "bilingual":
                    lang = r.choices(["vi", "en", "mixed"], weights=[60, 25, 15], k=1)[0]
                else:
                    lang = c.lang
                sub = topic_pack.get("subtopics", {}).get("vi" if vi else "en") or ["chuyện chung"]
                if intent == "casual_life":
                    seed = r.choice(lx.LIFE_TOPICS_VI if vi else lx.LIFE_TOPICS_EN)
                elif intent == "discussion" and r.random() < 0.45:
                    seed = r.choice(lx.SOCIAL_TOPICS_VI if vi else lx.SOCIAL_TOPICS_EN)
                else:
                    seed = r.choice(sub)
                fact_id = None
                if ch_facts and _ts(ch_facts[0].effective_at) <= t and not is_thread:
                    fact_id = ch_facts.pop(0).id
                    stats["facts_placed"] += 1
                    n = max(n, 4)  # noqa: PLW2901 - frozen while M generates (session ids)
                sid = f"{ch.id}:{k}"
                plan = SessionPlan(
                    id=sid,
                    channel_id=ch.id,
                    community_idx=c.idx,
                    start=_iso(t),
                    n_turns=n,
                    intent=intent,
                    lang=lang,
                    topic_seed=seed,
                    speakers=[asdict(Speaker(letters[i], m.user_idx, m.id)) for i, m in enumerate(chosen)],
                    fact_id=fact_id,
                    thread_anchor=r.choice(anchors[-20:]) if is_thread else None,
                    order=k,
                )
                if not is_thread and intent != "short":
                    anchors.append(sid)
                stats["sessions"] += 1
                stats["turns"] += n
                stats["thread_sessions"] += int(is_thread)
                wr.write(asdict(plan))
    stats["sessions_file_rows"] = wr.count
    return stats


def iter_sessions(out: Path) -> Iterator[dict[str, Any]]:
    yield from read_rows(out / "plan", "sessions")
