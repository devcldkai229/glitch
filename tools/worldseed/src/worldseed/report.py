"""Target vs actual and distribution reports."""

from __future__ import annotations

import json
from collections import Counter
from pathlib import Path
from typing import Any

from .world import World


def _pct(c: Counter[str], n: int) -> dict[str, float]:
    return {k: round(100 * v / max(1, n), 2) for k, v in sorted(c.items())}


def world_report(w: World) -> dict[str, Any]:
    p = w.p
    users = w.users
    msgs_budget = sorted((ch.budget for ch in w.channels.values()), reverse=True)
    total = sum(msgs_budget) or 1
    top1 = msgs_budget[: max(1, len(msgs_budget) // 100)]
    active_m = sum(1 for m in w.memberships if m.status == "ACTIVE")
    return {
        "profile": p.name,
        "as_of": p.as_of.isoformat(),
        "targets_vs_actual": {
            "users": [p.t("users"), len(users)],
            "communities": [p.t("communities"), len(w.communities)],
            "channels": [p.t("channels"), len(w.channels)],
            "memberships_total": [p.t("memberships"), len(w.memberships)],
            "memberships_active": active_m,
            "message_budget": [p.t("messages"), sum(msgs_budget)],
            "facts": len(w.facts),
        },
        "user_origin_pct": _pct(Counter(u.origin for u in users), len(users)),
        "user_status_pct": _pct(Counter(u.status for u in users), len(users)),
        "user_visibility_pct": _pct(Counter(u.visibility for u in users), len(users)),
        "age_band_pct": _pct(Counter(u.age_band for u in users), len(users)),
        "lurker_pct": round(100 * sum(1 for u in users if u.activity == 0) / len(users), 2),
        "plus_users": sum(1 for u in users if u.plan == "PLUS"),
        "community_lang_pct": _pct(Counter(c.lang for c in w.communities), len(w.communities)),
        "community_size": dict(Counter(c.size for c in w.communities)),
        "community_plan": dict(Counter(c.plan for c in w.communities)),
        "community_state": dict(Counter(c.state for c in w.communities)),
        "ai_enabled": sum(1 for c in w.communities if c.ai_enabled),
        "topics_covered": len({c.topic for c in w.communities}),
        "channel_visibility": dict(Counter(ch.visibility for ch in w.channels.values())),
        "channel_type": dict(Counter(ch.channel_type for ch in w.channels.values())),
        "channel_state": dict(Counter(ch.state for ch in w.channels.values())),
        "membership_status": dict(Counter(m.status for m in w.memberships)),
        "stress": {
            c.stress: {"community": c.slug, "channels": len(c.channel_ids), "roles": len(c.roles)}
            for c in w.communities
            if c.stress
        },
        "max_overrides_per_channel": max((len(ch.overrides) for ch in w.channels.values()), default=0),
        "budget_top1pct_share": round(sum(top1) / total, 3),
        "budget_channels_under_20_pct": round(100 * sum(1 for b in msgs_budget if b < 20) / len(msgs_budget), 1),
        "hot_channels": [{"id": h, "budget": w.channels[h].budget} for h in w.report.get("hot_channels", [])],
        "max_members_active": max(Counter(m.community_idx for m in w.memberships if m.status == "ACTIVE").values()),
    }


LENGTH_BUCKETS = (10, 30, 80, 160, 400)


def _bucket(n: int) -> str:
    for b in LENGTH_BUCKETS:
        if n <= b:
            return f"<={b}"
    return f">{LENGTH_BUCKETS[-1]}"


def generation_report(out: Path) -> dict[str, Any]:
    """What the LLM produced so far, from the journal: volume against the plan,
    turn length and style per community language, validator rejections.
    No human looked at the text: `human_review` is always NOT_RUN."""
    from .generate import iter_journal
    from .quality import classify_style
    from .shards import read_rows

    lang_of = {int(c["idx"]): c["lang"] for c in read_rows(out / "world", "communities")}
    planned = json.loads((out / "reports" / "sessions.json").read_text(encoding="utf-8-sig"))
    sessions = turns = 0
    per_session: Counter[str] = Counter()
    length: Counter[str] = Counter()
    style: dict[str, Counter[str]] = {}
    models: Counter[str] = Counter()
    for row in iter_journal(out / "gen"):
        sessions += 1
        ts = row.get("turns") or []
        turns += len(ts)
        per_session[_bucket(len(ts))] += 1
        models[f"{row.get('model')}|{row.get('prompt_version')}"] += 1
        lang = lang_of.get(int(row.get("community_idx", -1)), "en")
        for t in ts:
            text = str(t.get("t") or "")
            length[_bucket(len(text))] += 1
            style.setdefault(lang, Counter())[classify_style(text, lang)] += 1
    failed_path = out / "gen" / "failed.jsonl"
    failed = 0
    if failed_path.exists():
        with open(failed_path, encoding="utf8") as f:
            failed = sum(1 for line in f if line.strip())
    return {
        "profile": out.name,
        "human_review": "NOT_RUN",
        "sessions": [planned.get("sessions"), sessions],
        "turns": [planned.get("turns"), turns],
        "progress_pct": round(100 * sessions / max(1, int(planned.get("sessions") or 0)), 2),
        "failed_sessions": failed,
        "turns_per_session": dict(sorted(per_session.items())),
        "turn_chars": dict(sorted(length.items())),
        "style_pct_by_lang": {lang: _pct(c, sum(c.values())) for lang, c in sorted(style.items())},
        "model_prompt": dict(models),
    }
