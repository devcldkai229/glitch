"""Target vs actual and distribution reports."""

from __future__ import annotations

from collections import Counter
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
