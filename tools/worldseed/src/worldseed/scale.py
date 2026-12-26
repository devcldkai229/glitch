"""Composed worlds at scale: X1..X3 next to M, and dialogue for M's silent channels.

Memory stays bounded: sessions are streamed channel by channel and each
channel's rows are written before the next one is composed.
"""

from __future__ import annotations

import json
import shutil
from collections import Counter
from collections.abc import Callable, Iterable, Iterator
from itertools import groupby
from pathlib import Path
from typing import Any

from . import composer
from . import materialize as mz
from .core import GENERATOR_VERSION, Profile, rng
from .sessions import Eligibility, plan_sessions
from .shards import read_rows
from .world import Membership, World

Log = Callable[[str], None]
NOTIF_FLUSH = 150_000


def _speakers(w: World, plan: dict[str, Any], m_by_id: dict[str, Membership]) -> list[dict[str, Any]]:
    out = []
    for s in plan["speakers"]:
        u = w.users[s["user_idx"]]
        m = m_by_id.get(s["membership_id"])
        out.append(
            {
                "letter": s["letter"],
                "name": ((m.nickname if m else None) or u.first_name or u.display_name)[:30],
                "age_band": u.age_band,
                "gender": u.gender,
                "voice": u.voice,
            }
        )
    return out


def _compose(w: World, plan: dict[str, Any], m_by_id: dict[str, Membership], facts: dict[str, Any]) -> dict[str, Any]:
    c = w.communities[plan["community_idx"]]
    fact = facts.get(plan["fact_id"]) if plan.get("fact_id") else None
    turns = composer.compose(
        rng(w.p.seed, composer.COMPOSER_VERSION, plan["id"]),
        n=plan["n_turns"],
        lang=plan["lang"],
        topic=c.topic,
        intent=plan["intent"],
        speakers=_speakers(w, plan, m_by_id),
        fact=fact.statement.split("|", 1)[1] if fact else None,
    )
    return {"session_id": plan["id"], "turns": turns, "model": composer.COMPOSER_VERSION}


def _write(
    w: World, out: Path, plans: Iterable[dict[str, Any]], *, full: bool, skip: Callable[[str], bool], log: Log
) -> dict[str, Any]:
    building = out / "operational.building"
    if building.exists():
        shutil.rmtree(building)
    o = mz.Out(building)
    stats: Counter[str] = Counter()
    if full:
        mz.identity_rows(w, o)
        mz.subscription_rows(w, o, stats)
        log("identity and subscription rows written")
    elig = Eligibility(w)
    m_by_id = {m.id: m for m in w.memberships}
    facts = {f.id: f for f in w.facts}
    ch_stats: dict[str, dict[str, Any]] = {}
    notif: list[dict[str, Any]] = []
    next_log = 250_000
    for ch_id, group in groupby(plans, key=lambda p: p["channel_id"]):
        if skip(ch_id):
            continue
        pl = {p["id"]: p for p in group}
        gen = {sid: _compose(w, p, m_by_id, facts) for sid, p in pl.items()}
        mz.messaging_rows(
            w,
            o,
            pl,
            gen,
            [w.channels[ch_id]],
            elig,
            stats,
            ch_stats,
            notif,
            None,
            m_by_id,
            react_rate=float(w.p.targets.get("react_rate", 0.17)),
            cursor_cap=40,
        )
        elig._cache.clear()
        if len(notif) >= NOTIF_FLUSH:
            mz.notification_rows(w, o, notif, elig, stats)
            notif = []
            elig._cache.clear()
        if stats["messages"] >= next_log:
            log(f"{stats['messages']} messages, {len(ch_stats)} channels")
            next_log += 250_000
    if notif:
        mz.notification_rows(w, o, notif, elig, stats)
    if full:
        mz.notification_static_rows(w, o, stats)
        mz.community_rows(w, o, ch_stats)
    files = o.close()
    manifest = {
        "generator": GENERATOR_VERSION,
        "composer": composer.COMPOSER_VERSION,
        "profile": w.p.name,
        "seed": w.p.seed,
        "as_of": w.p.as_of.isoformat(),
        "human_review": "NOT_RUN",
        "training_enabled": False,
        "stats": dict(stats),
        "tables": files,
    }
    (building / "manifest.json").write_text(json.dumps(manifest, ensure_ascii=False, indent=2), encoding="utf8")
    final = out / "operational"
    if final.exists():
        shutil.rmtree(final)
    building.rename(final)
    return {"stats": dict(stats), "rows": {k: v["rows"] for k, v in files.items()}}


def _others(root: Path, me: str) -> Iterator[Path]:
    for d in sorted(root.iterdir()):
        if d.is_dir() and d.name != me and (d / "world").is_dir():
            yield d


def build(p: Profile, root: Path, log: Log) -> dict[str, Any]:
    """World, sessions and rows of one composed profile."""
    if not p.composed:
        raise SystemExit(f"profile {p.name} is not a composed profile")
    out = root / p.name
    w = World(p)
    for d in _others(root, p.name):
        w.taken_handles |= {r["handle"] for r in read_rows(d / "world", "users")}
        w.taken_slugs |= {r["slug"] for r in read_rows(d / "world", "communities")}
    w.build()
    w.save(out)
    log(f"world built: {len(w.users)} users, {len(w.communities)} communities, {len(w.channels)} channels")
    if not any((out / "plan").glob("sessions-*.jsonl.zst")):
        log("sessions: " + json.dumps(plan_sessions(w, out)))
    res = _write(w, out, read_rows(out / "plan", "sessions"), full=True, skip=lambda _: False, log=log)
    _accounts(w, out)
    return res


def _accounts(w: World, out: Path) -> None:
    """Input files for Identity's migrate-accounts, which creates the logins (owner-run)."""
    rep = out / "reports"
    rep.mkdir(parents=True, exist_ok=True)
    demo = []
    with open(rep / "demo-accounts-subs.jsonl", "w", encoding="utf8", newline="\n") as f:
        for u in w.users:
            if u.status == "DELETED":
                continue
            email = f"{u.handle.replace('_', '.').strip('.')}@demo.glitch.test"
            f.write(json.dumps({"email": email, "sub": mz.native_subject(w.p, u.idx)}) + "\n")
            demo.append({"email": email, "user_id": u.id})
    (rep / "demo-accounts.json").write_text(json.dumps(demo), encoding="utf8")


def fill(p: Profile, root: Path, target: Any, log: Log) -> dict[str, Any]:
    """Dialogue for the channels of a loaded world that have no message yet.

    Written to `<profile>-FILL/operational`; channels that hold even one real
    message are left alone, so sequence numbers never collide."""
    w = World.load(p, root / p.name)
    silent = {
        r[0]
        for r in target.query(
            "select c.id from community.channels c where not exists "
            "(select 1 from messaging.channel_sequences s where s.channel_id = c.id) "
            "and not exists (select 1 from messaging.messages m where m.channel_id = c.id)"
        )
    }
    ok = {
        ch.id
        for ch in w.channels.values()
        if ch.id in silent and w.communities[ch.community_idx].lang in ("vi", "en", "bilingual")
    }
    log(f"{len(ok)} silent channels to fill")
    out = root / f"{p.name}-FILL"
    out.mkdir(parents=True, exist_ok=True)
    return _write(
        w, out, read_rows(root / p.name / "plan", "sessions"), full=False, skip=lambda c: c not in ok, log=log
    )
