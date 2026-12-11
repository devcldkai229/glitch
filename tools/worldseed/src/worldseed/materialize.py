"""Materializer: world + accepted sessions → operational rows per owner schema.

Rows carry only real columns (DB defaults fill the rest). Values that are not
JSON-native use tagged strings the loader converts by column type:
bytea → hex, bit(128) → '0101…', timestamps → ISO 8601 UTC. Counters
(member_count, message_count, channel last_seq, thread reply counts, reaction
counts) are derived from the rows written, never set independently.
"""

from __future__ import annotations

import hashlib
import json
import random
import shutil
from collections import Counter, defaultdict
from collections.abc import Iterator
from datetime import datetime, timedelta
from pathlib import Path
from typing import Any

from . import lexicon as lx
from . import perm
from .core import GENERATOR_VERSION, SEED_ISSUER, det_bytes, rng, uuid7_at
from .generate import iter_journal
from .quality import classify_style
from .sessions import Eligibility
from .shards import ShardWriter, read_rows
from .world import Channel, Community, Membership, World, _iso, _ts

PLAN_VERSION_IDS = {
    "FREE": "01a1f000-0000-7000-8001-000000000001",
    "PLUS": "01a1f000-0000-7000-8001-000000000002",
    "COMMUNITY_FREE": "01a1f000-0000-7000-8001-000000000003",
    "COMMUNITY_PRO": "01a1f000-0000-7000-8001-000000000004",
}
PLAN_PRICE = {"PLUS": 499, "COMMUNITY_PRO": 1999}
TRIAL_DAYS = {"PLUS": 7, "COMMUNITY_PRO": 14}
# Live plan_entitlements (subscription migrations 00007), audited 2026-11-26.
ENTITLEMENTS = {
    "FREE": {"ai.tokens_month": (False, 0), "community.owned_max": (True, 5)},
    "PLUS": {"ai.tokens_month": (True, 200000), "community.owned_max": (True, 50)},
    "COMMUNITY_FREE": {
        "ai.tokens_month": (False, 0),
        "community.channel_max": (True, 100),
        "community.member_limit": (True, 500),
        "media.live_minutes_month": (False, 0),
        "message.attachment_max_mb": (True, 10),
        "upload.storage_mb_month": (True, 1024),
    },
    "COMMUNITY_PRO": {
        "ai.tokens_month": (True, 2000000),
        "community.channel_max": (True, 500),
        "community.member_limit": (True, 50000),
        "media.live_minutes_month": (True, 3000),
        "message.attachment_max_mb": (True, 100),
        "upload.storage_mb_month": (True, 51200),
    },
}
TEST_CARDS = [
    ("VISA", "4242"),
    ("MASTERCARD", "4444"),
    ("JCB", "0000"),
    ("NAPAS", "1111"),
    ("VISA", "1881"),
    ("VISA", "0002"),
    ("MASTERCARD", "9995"),
]
EMOJI_KEYS = [e.replace("️", "") for e in lx.EMOJI_COMMON]
BUCKET = "glitch-local-assets"
PREVIEW = 140


def _hex(b: bytes) -> str:
    return b.hex()


def preview(body: str) -> str:
    s = " ".join(body.split())
    return s if len(s) <= PREVIEW else s[: PREVIEW - 1].rstrip() + "…"


class Out:
    """One ShardWriter per (schema, table) plus counts for the manifest."""

    def __init__(self, root: Path) -> None:
        self.root = root
        self.writers: dict[str, ShardWriter] = {}

    def w(self, schema: str, table: str, row: dict[str, Any]) -> None:
        key = f"{schema}.{table}"
        if key not in self.writers:
            self.writers[key] = ShardWriter(self.root / schema, table)
        self.writers[key].write(row)

    def close(self) -> dict[str, Any]:
        return {k: w.close() for k, w in self.writers.items()}


# --------------------------------------------------------------------- identity
NATIVE_ISSUER = "https://auth.glitch.local"  # Identity's own issuer (GL-ADR-065); new users are never Cognito users


def native_subject(p: Any, idx: int) -> str:
    """The auth_accounts id a composed user gets (the owner's migrate-accounts run creates the login)."""
    return uuid7_at(p.start, f"account:{p.name}:{idx}")


def identity_rows(w: World, o: Out) -> None:
    p = w.p
    for u in w.users:
        r = rng(p.seed, "id-rows", u.idx)
        created = _ts(u.created_at)
        deleted_at = None
        status_changed = None
        if u.status != "ACTIVE":
            status_changed = _iso(created + (p.as_of - created) * r.uniform(0.6, 0.98))
        if u.status == "DELETED":
            deleted_at = status_changed
        vi = u.write_lang == "vi"
        bio = None
        if r.random() < 0.5:
            topic = r.choice(u.interests).split(".")[-1]
            bio = (
                r.choice(
                    [
                        f"{u.occupation}. Thích {topic}, cà phê và những cuộc trò chuyện dài.",
                        f"{u.occupation} · mê {topic} · hay ngồi quán lúc tối",
                        f"Đang học thêm về {topic}. Nhắn mình nếu cùng sở thích nhé!",
                    ]
                )
                if vi
                else r.choice(
                    [
                        f"{u.occupation}. Into {topic}, good coffee and long chats.",
                        f"{u.occupation} · {topic} nerd · usually online late",
                        f"learning {topic} one weekend at a time",
                    ]
                )
            )[:280]
        o.w(
            "identity",
            "user_profiles",
            {
                "id": u.id,
                "oidc_issuer": NATIVE_ISSUER if p.composed else SEED_ISSUER,
                "oidc_subject": native_subject(p, u.idx) if p.composed else f"seed-{p.name.lower()}-{u.idx}",
                "handle": u.handle,
                "handle_normalized": u.handle.lower(),
                "display_name": u.display_name,
                "bio": bio,
                "locale": u.locale,
                "timezone": u.tz,
                "status": u.status,
                "status_reason": {"SUSPENDED": "SEED_POLICY", "DEACTIVATED": "USER_REQUEST"}.get(u.status),
                "status_changed_at": status_changed,
                "last_seen_at": _iso(p.as_of - timedelta(hours=r.uniform(0.2, 900))),
                "profile_visibility": u.visibility,
                "deleted_at": deleted_at,
                "created_at": u.created_at,
                "updated_at": status_changed or u.created_at,
                "avatar_kind": "DICEBEAR" if u.avatar_seed else "NONE",
                "avatar_style": "critters" if u.avatar_seed else None,
                "avatar_seed": u.avatar_seed,
                "onboarding_completed_at": _iso(created + timedelta(minutes=r.randint(2, 40)))
                if r.random() < 0.94
                else None,
            },
        )
        o.w(
            "identity",
            "user_preferences",
            {
                "id": uuid7_at(created, f"pref:{u.id}"),
                "user_id": u.id,
                "allow_dm": r.random() < 0.6,
                "allow_mentions": r.random() < 0.95,
                "allow_discovery": r.random() < 0.7,
                "allow_ai_features": r.random() < 0.55,
                "allow_model_training": False,
                "safety_filter_level": r.choice([1, 1, 1, 2, 0, 3]),
                "notify_push": r.random() < 0.8,
                "notify_email": r.random() < 0.2,
                "digest_frequency": r.choice(["OFF", "OFF", "DAILY", "WEEKLY", "INSTANT"]),
                "created_at": u.created_at,
                "updated_at": u.created_at,
            },
        )
        for t in u.interests:
            o.w(
                "identity",
                "user_topic_interests",
                {
                    "id": uuid7_at(created, f"int:{u.id}:{t}"),
                    "user_id": u.id,
                    "topic_key": t,
                    "weight": round(r.uniform(0.4, 1.0), 2),
                    "source": "EXPLICIT",
                    "captured_at": u.created_at,
                    "created_at": u.created_at,
                    "updated_at": u.created_at,
                },
            )
        if u.status in ("ACTIVE", "DELETION_PENDING"):
            for k in range(r.choice([0, 1, 1, 2, 3])):
                st = created + (p.as_of - created) * r.uniform(0.3, 1.0)
                revoked = r.random() < 0.3
                o.w(
                    "identity",
                    "user_sessions_audit",
                    {
                        "id": uuid7_at(st, f"sess:{u.id}:{k}"),
                        "user_id": u.id,
                        "session_hash": _hex(det_bytes(f"sess:{u.id}:{k}")),
                        "device_label": r.choice(
                            [
                                "Chrome trên Windows",
                                "Safari on iPhone",
                                "Firefox on Linux",
                                "Edge on Windows",
                                "Chrome on Android",
                                "Safari on macOS",
                            ]
                        ),
                        "started_at": _iso(st),
                        "last_active_at": _iso(min(p.as_of, st + timedelta(hours=r.uniform(1, 400)))),
                        "revoked_at": _iso(min(p.as_of, st + timedelta(hours=r.uniform(1, 300)))) if revoked else None,
                        "revocation_reason": "USER_SIGNED_OUT" if revoked else None,
                        "ip_prefix": f"203.0.113.{r.randint(0, 255)}/32",
                        "user_agent_hash": _hex(det_bytes(f"ua:{u.id}:{k}")),
                        "created_at": _iso(st),
                        "updated_at": _iso(st),
                    },
                )
        if u.status in ("DELETION_PENDING", "DELETED") or (u.status == "ACTIVE" and r.random() < 0.004):
            req_at = _ts(status_changed) if status_changed else created + (p.as_of - created) * r.uniform(0.5, 0.95)
            state = {"DELETION_PENDING": "SCHEDULED", "DELETED": "COMPLETED"}.get(u.status, "CANCELLED")
            o.w(
                "identity",
                "account_deletion_requests",
                {
                    "id": uuid7_at(req_at, f"del:{u.id}"),
                    "user_id": u.id,
                    "requested_at": _iso(req_at),
                    "scheduled_for": _iso(req_at + timedelta(days=30)),
                    "state": state,
                    "processed_at": _iso(req_at + timedelta(days=30)) if state == "COMPLETED" else None,
                    "cancelled_at": _iso(req_at + timedelta(days=r.randint(1, 20))) if state == "CANCELLED" else None,
                    "idempotency_key": uuid7_at(req_at, f"delkey:{u.id}"),
                    "created_at": _iso(req_at),
                    "updated_at": _iso(req_at),
                },
            )
    # Blocks (~2% of users block someone they share a community with, or anyone).
    r = rng(p.seed, "blocks")
    seen: set[tuple[int, int]] = set()
    for u in w.users:
        if u.status != "ACTIVE" or r.random() > 0.02:
            continue
        for _ in range(r.randint(1, 3)):
            v = r.randrange(len(w.users))
            if v == u.idx or (u.idx, v) in seen:
                continue
            seen.add((u.idx, v))
            at = max(_ts(u.created_at), _ts(w.users[v].created_at)) + timedelta(days=r.randint(1, 60))
            at = min(at, p.as_of - timedelta(hours=1))
            o.w(
                "identity",
                "user_blocks",
                {
                    "id": uuid7_at(at, f"block:{u.id}:{v}"),
                    "blocker_user_id": u.id,
                    "blocked_user_id": w.users[v].id,
                    "reason_code": r.choice(["USER_CHOICE", "USER_CHOICE", "SAFETY", None]),
                    "created_at": _iso(at),
                    "updated_at": _iso(at),
                },
            )


# -------------------------------------------------------------------- community
def community_rows(w: World, o: Out, ch_stats: dict[str, dict[str, Any]]) -> None:
    p = w.p
    by_comm: dict[int, list[Membership]] = defaultdict(list)
    for m in w.memberships:
        by_comm[m.community_idx].append(m)
    for c in w.communities:
        r = rng(p.seed, "comm-rows", c.idx)
        ms = by_comm[c.idx]
        active = sum(1 for m in ms if m.status == "ACTIVE")
        rules = c.rules or _default_rules(c, r)
        settings = {
            "rules": rules,
            "ai": {"enabled": c.ai_enabled, "disabled_channel_ids": c.ai_disabled_channel_ids},
            "topic_keys": topic_keys(c),
        }
        upd = c.archived_at or c.deleted_at or c.created_at
        o.w(
            "community",
            "communities",
            {
                "id": c.id,
                "owner_user_id": w.users[c.owner_idx].id,
                "slug": c.slug,
                "slug_normalized": c.slug,
                "name": c.name,
                "description": c.description[:2000],
                "visibility": c.visibility,
                "join_policy": c.join_policy,
                "member_limit": c.member_limit,
                "member_count": active,
                "state": c.state,
                "settings": json.dumps(settings, ensure_ascii=False),
                "archived_at": c.archived_at,
                "deleted_at": c.deleted_at,
                "created_at": c.created_at,
                "updated_at": upd,
            },
        )
        for k, role in enumerate(c.roles):
            o.w(
                "community",
                "community_roles",
                {
                    "id": role.id,
                    "community_id": c.id,
                    "name": role.name,
                    "priority": role.priority,
                    "allow_bits": perm.bitstring(role.allow | (perm.EVERYONE_LATER_ALLOW if role.is_default else 0)),
                    "deny_bits": perm.bitstring(role.deny),
                    "is_default": role.is_default,
                    "color_hex": role.color,
                    "position": k,
                    "created_at": c.created_at,
                    "updated_at": c.created_at,
                },
            )
        for cat in c.categories:
            o.w(
                "community",
                "channel_categories",
                {
                    "id": cat["id"],
                    "community_id": c.id,
                    "name": cat["name"],
                    "position": cat["position"],
                    "state": cat["state"],
                    "created_at": c.created_at,
                    "updated_at": c.created_at,
                },
            )
        for cid in c.channel_ids:
            ch = w.channels[cid]
            st = ch_stats.get(cid, {})
            o.w(
                "community",
                "channels",
                {
                    "id": ch.id,
                    "community_id": c.id,
                    "category_id": ch.category_id,
                    "name": ch.name,
                    "slug": ch.slug,
                    "channel_type": ch.channel_type,
                    "visibility": ch.visibility,
                    "topic": ch.topic or None,
                    "position": ch.position,
                    "slowmode_seconds": ch.slowmode_seconds,
                    "nsfw": ch.nsfw,
                    "retention_days": ch.retention_days,
                    "message_count": st.get("count", 0),
                    "last_message_id": st.get("last_id"),
                    "state": ch.state,
                    "archived_at": ch.archived_at,
                    "created_at": ch.created_at,
                    "updated_at": ch.archived_at or ch.created_at,
                },
            )
            for k, ov in enumerate(ch.overrides):
                o.w(
                    "community",
                    "channel_permission_overrides",
                    {
                        "id": uuid7_at(_ts(ch.created_at), f"ov:{ch.id}:{k}"),
                        "channel_id": ch.id,
                        "community_id": c.id,
                        "principal_type": ov["principal_type"],
                        "principal_id": ov["principal_id"],
                        "allow_bits": perm.bitstring(ov["allow"]),
                        "deny_bits": perm.bitstring(ov["deny"]),
                        "created_at": ch.created_at,
                        "updated_at": ch.created_at,
                    },
                )
        owner = w.users[c.owner_idx]
        for m in ms:
            u = w.users[m.user_idx]
            created = m.joined_at or c.created_at
            o.w(
                "community",
                "community_memberships",
                {
                    "id": m.id,
                    "community_id": c.id,
                    "user_id": u.id,
                    "status": m.status,
                    "joined_at": m.joined_at,
                    "left_at": m.left_at,
                    "banned_until": m.banned_until,
                    "ban_reason": ("Spam liên tục" if c.lang in ("vi", "bilingual") else "Repeated spam")
                    if m.status == "BANNED"
                    else None,
                    "invited_by_user_id": w.users[m.invited_by_idx].id if m.invited_by_idx is not None else None,
                    "nickname": m.nickname,
                    "muted_until": m.muted_until,
                    "last_active_at": _iso(min(p.as_of, _ts(created) + timedelta(days=r.randint(0, 200))))
                    if m.joined_at
                    else None,
                    "created_at": created,
                    "updated_at": m.left_at or created,
                },
            )
            for g in m.grants:
                o.w(
                    "community",
                    "membership_role_grants",
                    {
                        "id": uuid7_at(_ts(g["granted_at"]), f"grant:{m.id}:{g['role_id']}"),
                        "community_id": c.id,
                        "membership_id": m.id,
                        "role_id": g["role_id"],
                        "granted_by_user_id": owner.id,
                        "granted_at": g["granted_at"],
                        "expires_at": g["expires_at"],
                        "created_at": g["granted_at"],
                        "updated_at": g["granted_at"],
                    },
                )
            if m.status == "BANNED" and m.left_at:
                o.w(
                    "community",
                    "member_ban_records",
                    {
                        "id": uuid7_at(_ts(m.left_at), f"ban:{m.id}"),
                        "community_id": c.id,
                        "user_id": u.id,
                        "actor_user_id": owner.id,
                        "reason": "Spam",
                        "starts_at": m.left_at,
                        "ends_at": m.banned_until,
                        "status": "ACTIVE" if (m.banned_until is None or _ts(m.banned_until) > p.as_of) else "EXPIRED",
                        "created_at": m.left_at,
                        "updated_at": m.left_at,
                    },
                )
        # Invites: a few per community, some redeemed by members who joined through them.
        if c.state == "ACTIVE":
            for k in range(r.choice([0, 1, 1, 2, 3])):
                at = _ts(c.created_at) + (p.as_of - _ts(c.created_at)) * r.uniform(0, 0.95)
                code = det_bytes(f"invite:{c.id}:{k}", 16).hex()[:10]
                state = r.choice(["ACTIVE", "ACTIVE", "REVOKED", "EXPIRED"])
                max_uses = r.choice([None, 5, 10, 50])
                used = 0 if max_uses is None else r.randint(0, max_uses)
                inv_id = uuid7_at(at, f"invite:{c.id}:{k}")
                o.w(
                    "community",
                    "community_invites",
                    {
                        "id": inv_id,
                        "community_id": c.id,
                        "code_hash": _hex(hashlib.sha256(code.encode()).digest()),
                        "code_prefix": code[:4],
                        "created_by_user_id": owner.id,
                        "max_uses": max_uses,
                        "used_count": used,
                        "expires_at": _iso(at + timedelta(days=r.choice([1, 7, 30])))
                        if state != "ACTIVE" or r.random() < 0.5
                        else None,
                        "state": state,
                        "revoked_at": _iso(at + timedelta(days=1)) if state == "REVOKED" else None,
                        "created_at": _iso(at),
                        "updated_at": _iso(at),
                    },
                )
        # One VOICE channel per live community (the world format predates voice, GL-ADR-032).
        if c.state != "DELETED":
            o.w(
                "community",
                "channels",
                {
                    "id": uuid7_at(_ts(c.created_at), f"voice:{c.id}"),
                    "community_id": c.id,
                    "category_id": None,
                    "name": "Phòng voice" if c.lang in ("vi", "bilingual") else "Voice",
                    "slug": "voice",
                    "channel_type": "VOICE",
                    "visibility": "INHERIT",
                    "topic": None,
                    "position": 9999,
                    "slowmode_seconds": None,
                    "nsfw": False,
                    "retention_days": None,
                    "message_count": 0,
                    "last_message_id": None,
                    "state": "ACTIVE",
                    "archived_at": None,
                    "created_at": c.created_at,
                    "updated_at": c.created_at,
                },
            )
        # Audit trail: channel creations and role grants (bounded).
        for cid in c.channel_ids[:12]:
            ch = w.channels[cid]
            o.w(
                "community",
                "access_policy_audit",
                {
                    "id": uuid7_at(_ts(ch.created_at), f"audit:{ch.id}"),
                    "community_id": c.id,
                    "resource_type": "CHANNEL",
                    "resource_id": ch.id,
                    "actor_user_id": owner.id,
                    "action": "channel.created",
                    "policy_version": 1,
                    "created_at": ch.created_at,
                },
            )


def topic_keys(c: Community) -> list[str]:
    """settings.topic_keys: primary topic first, then up to two secondary ones (Community caps at 3)."""
    return list(dict.fromkeys([c.topic, *c.topics2]))[:3]


def _default_rules(c: Community, r: random.Random) -> list[str]:
    if c.lang in ("vi", "bilingual"):
        pool = [
            "Tôn trọng nhau, không công kích cá nhân.",
            "Không spam, không quảng cáo khi chưa được phép.",
            "Đăng đúng kênh, hỏi đáp vào #hoi-dap.",
            "Không chia sẻ thông tin cá nhân của người khác.",
            "Tranh luận thoải mái nhưng giữ bình tĩnh.",
            "Nội dung nhạy cảm phải gắn cảnh báo.",
            "Link tải lậu sẽ bị xoá.",
            "Có góp ý gì cứ nhắn ban điều hành.",
        ]
    else:
        pool = [
            "Be kind; no personal attacks.",
            "No spam or self-promo without asking.",
            "Keep threads on topic.",
            "Don't share other people's private info.",
            "Disagree respectfully.",
            "Mark spoilers.",
            "No piracy links.",
        ]
    return r.sample(pool, r.randint(3, min(6, len(pool))))


# -------------------------------------------------------------------- messaging
def _delays(r: random.Random, turns: list[dict[str, Any]]) -> list[int]:
    out = []
    prev = None
    for t in turns:
        if prev is None:
            d = 0
        elif t["s"] == prev:
            d = int(r.uniform(3, 25))
        elif r.random() < 0.08:
            d = int(r.uniform(600, 10800))  # a reply hours later
        else:
            d = int(min(900, r.lognormvariate(3.6, 0.9)))
        out.append(d)
        prev = t["s"]
    return out


def _nonlexical(r: random.Random, lang: str) -> str:
    return r.choice(lx.NONLEXICAL_VI if lang in ("vi", "mixed") else lx.NONLEXICAL_EN)


def messaging_rows(
    w: World,
    o: Out,
    plans: dict[str, dict[str, Any]],
    gen: dict[str, dict[str, Any]],
    channels: list[Channel],
    elig: Eligibility,
    stats: Counter[str],
    ch_stats: dict[str, dict[str, Any]],
    notif: list[dict[str, Any]],
    stickers: Any = None,
    m_by_id: dict[str, Membership] | None = None,
    react_rate: float = 0.32,
    cursor_cap: int | None = None,
) -> None:
    p = w.p
    if m_by_id is None:
        m_by_id = {m.id: m for m in w.memberships}
    for ch in channels:
        c = w.communities[ch.community_idx]
        sess = sorted(
            (plans[sid] for sid in plans if plans[sid]["channel_id"] == ch.id), key=lambda x: (x["start"], x["order"])
        )
        if not sess:
            continue
        r = rng(p.seed, "msg", ch.id)
        hi = _ts(ch.archived_at or c.archived_at or c.deleted_at or _iso(p.as_of - timedelta(minutes=1)))
        msgs: list[dict[str, Any]] = []
        g_source = ""
        first_of_session: dict[str, int] = {}
        for plan in sess:
            g = gen.get(plan["id"])
            if not g:
                stats["sessions_missing_generation"] += 1
                continue
            g_source = g.get("model", "")
            sp = {s["letter"]: s for s in plan["speakers"]}
            turns = [t for t in g["turns"] if t["s"] in sp]
            # ~5% natural non-lexical replies (emoji, "ok", "=)))") from someone else in the chat.
            ext: list[dict[str, Any]] = []
            for t in turns:
                ext.append(t)
                if len(sp) > 1 and r.random() < 0.05:
                    other = r.choice([x for x in sp if x != t["s"]])
                    ext.append({"s": other, "t": _nonlexical(r, plan["lang"]), "nonlex": True})
                # ~3%: someone answers with a sticker that fits the mood of the line (catalog-aware).
                elif stickers is not None and len(sp) > 1 and r.random() < 0.03:
                    sid = stickers.pick(t["t"], r)
                    if sid:
                        other = r.choice([x for x in sp if x != t["s"]])
                        ext.append({"s": other, "t": "", "nonlex": True, "sticker": sid})
            delays = _delays(r, ext)
            t0 = _ts(plan["start"])
            ts = t0
            start_idx = len(msgs)
            for i, (t, d) in enumerate(zip(ext, delays, strict=True)):
                ts = ts + timedelta(seconds=d)
                if ts >= hi:
                    break
                m = m_by_id[sp[t["s"]]["membership_id"]]
                if m.left_at and _ts(m.left_at) <= ts:
                    continue  # left the community mid-conversation
                msgs.append(
                    {
                        "plan": plan,
                        "turn": i,
                        "speaker": sp[t["s"]],
                        "user_idx": m.user_idx,
                        "text": t["t"],
                        "ts": ts,
                        "letters": sp,
                        "nonlex": t.get("nonlex", False),
                        "sticker": t.get("sticker"),
                        "label": t if "arc" in t else None,
                    }
                )
            if len(msgs) > start_idx:
                first_of_session[plan["id"]] = start_idx
        if not msgs:
            continue
        msgs.sort(key=lambda x: (x["ts"], x["plan"]["order"], x["turn"]))
        # Assign ids and seq in chronological order.
        id_of: dict[tuple[str, int], str] = {}
        for seq, mm in enumerate(msgs, start=1):
            mm["seq"] = seq
            mm["id"] = uuid7_at(mm["ts"], f"m:{mm['plan']['id']}:{mm['turn']}")
            id_of[(mm["plan"]["id"], mm["turn"])] = mm["id"]
        root_of_session: dict[str, dict[str, Any]] = {}
        for mm in msgs:
            sid = mm["plan"]["id"]
            if sid not in root_of_session:
                root_of_session[sid] = mm
        anchored = {pl["thread_anchor"] for pl in sess if pl.get("thread_anchor")}
        root_ids = {root_of_session[a]["id"] for a in anchored if a in root_of_session}
        for mm in msgs:
            if mm["id"] in root_ids:
                mm["thread_id"] = uuid7_at(mm["ts"], f"thread:{mm['id']}")
        threads: dict[str, dict[str, Any]] = {}
        deleted_ids: set[str] = set()
        users = w.users
        for mm in msgs:
            plan = mm["plan"]
            u = users[mm["user_idx"]]
            text = mm["text"]
            rr = rng(p.seed, "m", mm["id"])
            # Mentions: "@b" → <@uuid>; announcements may use @everyone.
            mentions: list[str] = []
            for letter, s in mm["letters"].items():
                tok = f"@{letter}"
                if tok in text:
                    uid = users[s["user_idx"]].id
                    text = text.replace(tok, f"<@{uid}>")
                    if s["user_idx"] != mm["user_idx"]:
                        mentions.append(uid)
            thread_root = None
            anchor = plan.get("thread_anchor")
            if anchor and anchor in root_of_session:
                root = root_of_session[anchor]
                if root["seq"] < mm["seq"] and root["plan"]["id"] != plan["id"]:
                    thread_root = root
            reply_to = None
            if not thread_root and mm["turn"] > 0 and rr.random() < 0.15:
                prev = [
                    x
                    for x in msgs[max(0, mm["seq"] - 8) : mm["seq"] - 1]
                    if x["plan"]["id"] == plan["id"] and x["user_idx"] != mm["user_idx"] and x["id"] not in deleted_ids
                ]
                if prev:
                    reply_to = prev[-1]
            status = "ACTIVE"
            delete_reason = deleted_at = None
            if u.status == "DELETED":
                status, delete_reason = "DELETED", "ACCOUNT_DELETION"
                deleted_at = _iso(p.as_of - timedelta(days=rr.randint(1, 30)))
            elif rr.random() < 0.03 and mm["id"] not in root_ids:
                status, delete_reason = "DELETED", rr.choice(["USER", "USER", "USER", "MODERATOR"])
                deleted_at = _iso(mm["ts"] + timedelta(minutes=rr.randint(1, 600)))
            mod_state = "VISIBLE"
            if status == "ACTIVE":
                x = rr.random()
                mod_state = "PENDING" if x < 0.005 else "RESTRICTED" if x < 0.008 else "VISIBLE"
            revisions = []
            content_rev = 1
            edited_at = None
            body = text
            if status == "ACTIVE" and not mm["nonlex"] and rr.random() < 0.06 and len(text) > 8:
                versions = _edit_chain(rr, text, plan["lang"])
                body = versions[-1]
                et = mm["ts"]
                for k in range(1, len(versions)):
                    et = et + timedelta(seconds=rr.randint(20, 900))
                    revisions.append({"revision": k, "previous": versions[k - 1], "new": versions[k], "at": et})
                content_rev = len(versions)
                edited_at = et
            if status == "DELETED":
                deleted_ids.add(mm["id"])
            mm.update({"status": status, "body": body})
            fmt = "MARKDOWN" if "```" in body or "**" in body else "PLAIN"
            row = {
                "id": mm["id"],
                "community_id": c.id,
                "channel_id": ch.id,
                "channel_seq": mm["seq"],
                "author_user_id": u.id,
                "client_message_id": uuid7_at(mm["ts"], f"cmid:{mm['id']}"),
                "body_text": None if status == "DELETED" else body,
                "body_format": fmt,
                "reply_to_message_id": reply_to["id"] if reply_to else None,
                "thread_root_message_id": thread_root["id"] if thread_root else None,
                "kind": "USER",
                "status": status,
                "content_revision": content_rev,
                "edited_at": _iso(edited_at) if edited_at else None,
                "deleted_at": deleted_at,
                "delete_reason": delete_reason,
                "moderation_state": mod_state,
                # COPY cannot fall back to a column default per row, so every row carries these.
                "pinned_at": None,
                "attachments_count": 0,
                "sticker_id": None if status == "DELETED" else mm.get("sticker"),
                "created_at": _iso(mm["ts"]),
                "updated_at": deleted_at or (_iso(edited_at) if edited_at else _iso(mm["ts"])),
            }
            mm["row"] = row
            stats["messages"] += 1
            stats["style:" + classify_style(body, plan["lang"])] += 1
            stats["intent:" + plan["intent"]] += 1
            n = len(body)
            stats["len:<80" if n < 80 else "len:80-600" if n <= 600 else "len:>600"] += 1
            for k, rev in enumerate(revisions):
                o.w(
                    "messaging",
                    "message_revisions",
                    {
                        "id": uuid7_at(rev["at"], f"rev:{mm['id']}:{k}"),
                        "message_id": mm["id"],
                        "revision": rev["revision"],
                        "editor_user_id": u.id,
                        "previous_body": rev["previous"],
                        "new_body": rev["new"],
                        "edited_at": _iso(rev["at"]),
                        "created_at": _iso(rev["at"]),
                    },
                )
            if status == "ACTIVE":
                for uid in dict.fromkeys(mentions):
                    o.w(
                        "messaging",
                        "message_mentions",
                        {
                            "id": uuid7_at(mm["ts"], f"men:{mm['id']}:{uid}"),
                            "message_id": mm["id"],
                            "mentioned_user_id": uid,
                            "mention_type": "USER",
                            "notified_at": _iso(mm["ts"] + timedelta(seconds=1)),
                            "created_at": _iso(mm["ts"]),
                            "updated_at": _iso(mm["ts"]),
                        },
                    )
                    notif.append(
                        {
                            "type": "MENTION",
                            "recipient": uid,
                            "actor": u.id,
                            "c": c,
                            "ch": ch,
                            "msg": mm,
                            "thread": thread_root,
                        }
                    )
                if reply_to and reply_to["user_idx"] != mm["user_idx"]:
                    notif.append(
                        {
                            "type": "REPLY",
                            "recipient": users[reply_to["user_idx"]].id,
                            "actor": u.id,
                            "c": c,
                            "ch": ch,
                            "msg": mm,
                            "thread": None,
                        }
                    )
            if thread_root:
                # Messaging counts every reply ever sent (reply_count never drops on delete).
                th = threads.setdefault(
                    thread_root["id"],
                    {
                        "root_id": thread_root["id"],
                        "root": thread_root,
                        "creator": u.id,
                        "replies": 0,
                        "last_seq": 0,
                        "first_ts": mm["ts"],
                        "repliers": set(),
                    },
                )
                th["replies"] += 1
                th["last_seq"] = mm["seq"]
                if status == "ACTIVE" and mm["user_idx"] != thread_root["user_idx"] and u.id not in th["repliers"]:
                    th["repliers"].add(u.id)
                    notif.append(
                        {
                            "type": "REPLY",
                            "recipient": users[thread_root["user_idx"]].id,
                            "actor": u.id,
                            "c": c,
                            "ch": ch,
                            "msg": mm,
                            "thread": thread_root,
                        }
                    )
        # Reactions, attachments, pins on visible messages.
        react_pool = [m for m in (elig.by_comm.get(c.idx, []))]
        pins = 0
        pin_cap = 50 if ch.kind in ("stress",) or ch.id in w.report.get("hot_channels", [])[:1] else 6
        for mm in msgs:
            row = mm["row"]
            rr = rng(p.seed, "rx", mm["id"])
            if (
                row["status"] == "ACTIVE"
                and row["moderation_state"] == "VISIBLE"
                and react_pool
                and rr.random() < react_rate
            ):
                k = min(len(react_pool), max(1, int(rr.expovariate(0.45))))
                emojis = rr.sample(EMOJI_KEYS, min(len(EMOJI_KEYS), rr.choice([1, 1, 1, 2, 2, 3])))
                counts: Counter[str] = Counter()
                reacted: set[tuple[str, str]] = set()
                for _ in range(k):
                    m = rr.choice(react_pool)
                    if not m.joined_at or _ts(m.joined_at) > mm["ts"] or (m.left_at and _ts(m.left_at) <= mm["ts"]):
                        continue
                    if not perm.has(elig.bits(c, ch, m, mm["ts"]), perm.ADD_REACTIONS):
                        continue
                    e = rr.choice(emojis)
                    uid = w.users[m.user_idx].id
                    if (uid, e) in reacted:
                        continue
                    reacted.add((uid, e))
                    at = mm["ts"] + timedelta(seconds=rr.randint(5, 7200))
                    o.w(
                        "messaging",
                        "message_reactions",
                        {
                            "id": uuid7_at(at, f"rx:{mm['id']}:{uid}:{e}"),
                            "message_id": mm["id"],
                            "user_id": uid,
                            "emoji_key": "u:" + e,
                            "active": True,
                            "reacted_at": _iso(at),
                            "created_at": _iso(at),
                            "updated_at": _iso(at),
                        },
                    )
                    counts[e] += 1
                    stats["reactions"] += 1
                for e, cnt in counts.items():
                    o.w(
                        "messaging",
                        "message_reaction_counts",
                        {
                            "id": uuid7_at(mm["ts"], f"rxc:{mm['id']}:{e}"),
                            "message_id": mm["id"],
                            "emoji_key": "u:" + e,
                            "count": cnt,
                            "projection_version": cnt,
                            "created_at": row["created_at"],
                            "updated_at": row["created_at"],
                        },
                    )
            if row["status"] == "ACTIVE" and mm["plan"]["intent"] == "sharing" and rr.random() < 0.18:
                asset_id = uuid7_at(mm["ts"], f"asset:{mm['id']}")
                kind = rr.choice(["jpg", "jpg", "png", "pdf", "mp4"])
                ctype = {"jpg": "image/jpeg", "png": "image/png", "pdf": "application/pdf", "mp4": "video/mp4"}[kind]
                fname = (
                    rr.choice(["anh-chup", "IMG_", "screenshot", "tai-lieu", "photo", "clip"])
                    + f"{rr.randint(100, 9999)}.{kind}"
                )
                scan = "CLEAN" if rr.random() < 0.96 else rr.choice(["PENDING", "QUARANTINED", "FAILED"])
                o.w(
                    "messaging",
                    "uploaded_assets",
                    {
                        "id": asset_id,
                        "owner_user_id": row["author_user_id"],
                        "community_id": c.id,
                        "object_key": f"seed/{c.id}/{asset_id}.{kind}",
                        "storage_bucket": BUCKET,
                        "sha256": _hex(det_bytes(f"assetsha:{asset_id}")),
                        "original_filename": fname,
                        "content_type": ctype,
                        "size_bytes": rr.randint(40_000, 6_000_000),
                        "width_px": rr.choice([1280, 1080, 1920]) if kind in ("jpg", "png") else None,
                        "height_px": rr.choice([720, 1080, 1440]) if kind in ("jpg", "png") else None,
                        "scan_state": scan,
                        "upload_state": "FINALIZED",
                        "created_at": row["created_at"],
                        "updated_at": row["created_at"],
                    },
                )
                o.w(
                    "messaging",
                    "message_attachments",
                    {
                        "id": uuid7_at(mm["ts"], f"att:{mm['id']}"),
                        "message_id": mm["id"],
                        "asset_id": asset_id,
                        "position": 0,
                        "filename_snapshot": fname,
                        "mime_snapshot": ctype,
                        "scan_state": scan,
                        "created_at": row["created_at"],
                        "updated_at": row["created_at"],
                    },
                )
                row["attachments_count"] = 1
                stats["attachments"] += 1
            if (
                row["status"] == "ACTIVE"
                and pins < pin_cap
                and row["thread_root_message_id"] is None
                and (mm["plan"]["intent"] in ("announcement", "planning") or mm["plan"].get("fact_id"))
                and rr.random() < 0.3
            ):
                at = mm["ts"] + timedelta(minutes=rr.randint(1, 120))
                row["pinned_at"] = _iso(at)
                o.w(
                    "messaging",
                    "message_pins",
                    {
                        "id": uuid7_at(at, f"pin:{mm['id']}"),
                        "channel_id": ch.id,
                        "message_id": mm["id"],
                        "pinned_by_user_id": w.users[c.owner_idx].id,
                        "pinned_at": _iso(at),
                        "created_at": _iso(at),
                        "updated_at": _iso(at),
                    },
                )
                pins += 1
        for mm in msgs:
            o.w("messaging", "messages", mm["row"])
            lab = mm["label"]
            if lab:  # training sidecar, never loaded into the database
                o.w(
                    "labels",
                    "messages",
                    {
                        "message_id": mm["id"],
                        "session_id": mm["plan"]["id"],
                        "turn": mm["turn"],
                        "topic": c.topic,
                        "arc": lab["arc"],
                        "intent": lab["intent"],
                        "sentiment": lab["sentiment"],
                        "spam": lab["spam"],
                        "lang": lab["lang"],
                        "source": g_source,
                    },
                )
        for th in threads.values():
            rr = rng(p.seed, "th", th["root_id"])
            state = "OPEN" if rr.random() < 0.85 else rr.choice(["LOCKED", "ARCHIVED"])
            last_ts = th["first_ts"]
            o.w(
                "messaging",
                "threads",
                {
                    "id": th["root"]["thread_id"],
                    "community_id": c.id,
                    "channel_id": ch.id,
                    "root_message_id": th["root_id"],
                    "created_by_user_id": th["creator"],
                    "name": (th["root"]["row"]["body_text"] or "Thread")[:60],
                    "state": state,
                    "reply_count": th["replies"],
                    "last_reply_seq": th["last_seq"],
                    "archived_at": _iso(last_ts + timedelta(days=7)) if state == "ARCHIVED" else None,
                    "locked_at": _iso(last_ts + timedelta(days=2)) if state == "LOCKED" else None,
                    "created_at": _iso(th["first_ts"]),
                    "updated_at": _iso(th["first_ts"]),
                },
            )
            stats["threads"] += 1
        last = msgs[-1]
        o.w(
            "messaging",
            "channel_sequences",
            {
                "id": uuid7_at(_ts(ch.created_at), f"seq:{ch.id}"),
                "channel_id": ch.id,
                "community_id": c.id,
                "last_seq": last["seq"],
                "updated_at_source": _iso(last["ts"]),
                "created_at": ch.created_at,
                "updated_at": _iso(last["ts"]),
            },
        )
        ch_stats[ch.id] = {
            "count": len(msgs),
            "last_id": last["id"],
            "last_seq": last["seq"],
            "last_ts": _iso(last["ts"]),
        }
        # Read cursors for current members who can read the channel.
        writers = {x["user_idx"] for x in msgs}
        readers = elig.by_comm.get(c.idx, [])
        keep = 1.0 if cursor_cap is None else min(1.0, cursor_cap / max(1, len(readers)))
        for m in readers:
            if m.status != "ACTIVE":
                continue
            u = w.users[m.user_idx]
            rr = rng(p.seed, "rc", ch.id, m.id)
            if u.activity <= 0 and rr.random() > 0.3:
                continue
            if keep < 1.0 and m.user_idx not in writers and rr.random() > keep:
                continue
            if not perm.has(elig.bits(c, ch, m, p.as_of - timedelta(minutes=1)), perm.READ_HISTORY):
                continue
            frac = 1.0 if u.activity > 1 and rr.random() < 0.7 else rr.random()
            seq = max(0, min(last["seq"], int(last["seq"] * frac)))
            o.w(
                "messaging",
                "read_cursors",
                {
                    "id": uuid7_at(_ts(m.joined_at or c.created_at), f"rc:{m.id}:{ch.id}"),
                    "user_id": u.id,
                    "channel_id": ch.id,
                    "last_read_seq": seq,
                    "last_delivered_seq": last["seq"],
                    "read_at": ch_stats[ch.id]["last_ts"] if seq else None,
                    "created_at": m.joined_at or c.created_at,
                    "updated_at": ch_stats[ch.id]["last_ts"],
                },
            )
            stats["read_cursors"] += 1


def _edit_chain(r: random.Random, text: str, lang: str) -> list[str]:
    """Original + 1–3 real edits (typo fix, addition, correction)."""
    vi = lang in ("vi", "mixed")
    v = [text]
    for _ in range(r.choice([1, 1, 1, 2, 3])):
        cur = v[-1]
        op = r.random()
        if op < 0.35:
            new = cur + r.choice(
                [" (sửa lại chút)", " nha", " nhé mn", " 🙏"] if vi else [" (edited)", " btw", " fwiw", " 🙏"]
            )
        elif op < 0.7 and " " in cur:
            words = cur.split(" ")
            i = r.randrange(len(words))
            words[i] = words[i] + r.choice(["!", "...", ""]) if words[i] else words[i]
            new = " ".join(words).replace("  ", " ")
            if new == cur:
                new = cur + "."
        else:
            new = (
                r.choice(["À nhầm, ", "Đính chính: ", "Update: "])
                if vi
                else r.choice(["Correction: ", "Update: ", "Edit: "])
            ) + cur
        v.append(new[:4000])
    return v


# ----------------------------------------------------------------- notification
def notification_rows(w: World, o: Out, notif: list[dict[str, Any]], elig: Eligibility, stats: Counter[str]) -> None:
    p = w.p
    uid_idx = {u.id: u.idx for u in w.users}
    mem_by_cu = {(m.community_idx, m.user_idx): m for m in w.memberships}
    states: dict[str, dict[str, Any]] = {}
    for n in notif:
        rid = n["recipient"]
        ui = uid_idx.get(rid)
        if ui is None or w.users[ui].status != "ACTIVE":
            continue
        mm = n["msg"]
        c, ch = n["c"], n["ch"]
        m = mem_by_cu.get((c.idx, ui))
        if not m or not m.joined_at or _ts(m.joined_at) > mm["ts"] or (m.left_at and _ts(m.left_at) <= mm["ts"]):
            continue
        if not perm.has(elig.bits(c, ch, m, mm["ts"]), perm.VIEW_CHANNEL):
            continue
        rr = rng(p.seed, "n", mm["id"], rid, n["type"])
        at = mm["ts"] + timedelta(seconds=rr.randint(1, 4))
        age = (p.as_of - at).days
        state = "READ" if age > 3 and rr.random() < 0.85 else "DELIVERED" if rr.random() < 0.9 else "PENDING"
        body = mm["row"]["body_text"] or ""
        o.w(
            "notification",
            "notifications",
            {
                "id": uuid7_at(at, f"n:{mm['id']}:{rid}:{n['type']}"),
                "recipient_user_id": rid,
                "community_id": c.id,
                "channel_id": ch.id,
                "source_event_id": uuid7_at(mm["ts"], f"ev:{mm['id']}:{n['type']}"),
                "notification_type": n["type"],
                "actor_user_id": n["actor"],
                "object_type": "message",
                "object_id": mm["id"],
                "object_seq": mm["seq"],
                "thread_id": n["thread"]["thread_id"] if n.get("thread") else None,
                "body_preview": preview(body) if body else None,
                "state": state,
                "delivered_at": _iso(at) if state != "PENDING" else None,
                "read_at": _iso(at + timedelta(minutes=rr.randint(1, 3000))) if state == "READ" else None,
                "created_at": _iso(at),
                "updated_at": _iso(at),
            },
        )
        stats["notifications"] += 1
        if body:
            states[mm["id"]] = {
                "message_id": mm["id"],
                "revision": mm["row"]["content_revision"],
                "preview": preview(body)[:200],
                "deleted": False,
                "updated_at": mm["row"]["updated_at"],
            }
    for s in states.values():
        o.w("notification", "message_states", s)


def notification_static_rows(w: World, o: Out, stats: Counter[str]) -> None:
    p = w.p
    # SYSTEM notices for role grants (bounded) and a few preference rows.
    for m in w.memberships:
        if not m.grants or w.users[m.user_idx].status != "ACTIVE":
            continue
        c = w.communities[m.community_idx]
        g = m.grants[0]
        at = _ts(g["granted_at"])
        o.w(
            "notification",
            "notifications",
            {
                "id": uuid7_at(at, f"nsys:{m.id}"),
                "recipient_user_id": w.users[m.user_idx].id,
                "community_id": c.id,
                "source_event_id": uuid7_at(at, f"evsys:{m.id}"),
                "notification_type": "SYSTEM",
                "actor_user_id": w.users[c.owner_idx].id,
                "object_type": "role",
                "object_id": g["role_id"],
                "title": ("Bạn có vai trò mới" if c.lang in ("vi", "bilingual") else "You have a new role"),
                "state": "READ" if (p.as_of - at).days > 3 else "DELIVERED",
                "delivered_at": _iso(at),
                "read_at": _iso(at + timedelta(hours=2)) if (p.as_of - at).days > 3 else None,
                "created_at": _iso(at),
                "updated_at": _iso(at),
            },
        )
        stats["notifications"] += 1
    r = rng(p.seed, "nprefs")
    for u in w.users:
        if u.status == "ACTIVE" and r.random() < 0.15:
            at = _ts(u.created_at) + timedelta(days=r.randint(1, 30))
            o.w(
                "notification",
                "notification_preferences",
                {
                    "id": uuid7_at(at, f"np:{u.id}"),
                    "user_id": u.id,
                    "scope_type": "GLOBAL",
                    "mentions_only": r.random() < 0.4,
                    "deliver_in_app": True,
                    "deliver_email": r.random() < 0.2,
                    "digest_mode": r.choice(["OFF", "DAILY", "WEEKLY"]),
                    "created_at": _iso(at),
                    "updated_at": _iso(at),
                },
            )


# ----------------------------------------------------------------- subscription
def subscription_rows(w: World, o: Out, stats: Counter[str]) -> None:
    p = w.p
    # A separate range per composed world, so order codes never meet those of M.
    order_code = 9_000_000_000 + (int(p.name[1:]) * 100_000_000 if p.composed else 0)
    subs: list[tuple[str, str, str, datetime, str]] = []  # (type, id, plan, start, payer user id)
    holder_of = {u.id: u.display_name for u in w.users}
    for u in w.users:
        if u.plan == "PLUS" and u.status in ("ACTIVE", "DELETION_PENDING"):
            start = max(_ts(u.created_at), p.start) + timedelta(days=rng(p.seed, "substart", u.idx).randint(0, 200))
            subs.append(("USER", u.id, "PLUS", min(start, p.as_of - timedelta(days=2)), u.id))
    for c in w.communities:
        if c.plan == "COMMUNITY_PRO" and c.state != "DELETED":
            start = _ts(c.created_at) + timedelta(days=rng(p.seed, "substart-c", c.idx).randint(0, 30))
            subs.append(
                ("COMMUNITY", c.id, "COMMUNITY_PRO", min(start, p.as_of - timedelta(days=2)), w.users[c.owner_idx].id)
            )
    for stype, sid, plan, start, payer in subs:
        r = rng(p.seed, "sub", sid)
        outcome = r.choices(
            ["active", "trialing", "past_due", "grace", "canceled_end", "expired"], weights=[70, 6, 4, 3, 10, 7], k=1
        )[0]
        if plan == "COMMUNITY_PRO":
            outcome = (
                "active" if r.random() < 0.9 else r.choice(["past_due", "grace", "trialing"])
            )  # Pro communities stay entitled
        sub_id = uuid7_at(start, f"sub:{sid}")
        card_brand, last4 = (
            r.choice(TEST_CARDS[:5])
            if outcome in ("active", "trialing", "canceled_end", "expired")
            else r.choice(TEST_CARDS[5:])
        )
        pm_id = uuid7_at(start, f"pm:{sid}")
        holder = lx.ascii_fold(holder_of[payer]).upper()
        o.w(
            "subscription",
            "payment_methods",
            {
                "id": pm_id,
                "subscriber_type": stype,
                "subscriber_id": sid,
                "kind": "CARD",
                "brand": card_brand,
                "last4": last4,
                "exp_month": r.randint(1, 12),
                "exp_year": r.randint(2027, 2031),
                "holder_name": holder[:100],
                "fingerprint": _hex(det_bytes(f"fp:{sid}:{last4}")),
                "charge_behavior": {"0002": "DECLINE", "9995": "INSUFFICIENT_FUNDS"}.get(last4, "APPROVE"),
                "is_default": True,
                "status": "ACTIVE",
                "created_at": _iso(start),
                "updated_at": _iso(start),
            },
        )
        trial_end = start + timedelta(days=TRIAL_DAYS[plan])
        transitions = [("", "TRIALING", start, "SUBSCRIBE")]
        status = "TRIALING"
        period_start = start
        canceled_at = None
        cancel_at_end = False
        grace_until = None
        if outcome == "trialing" or trial_end > p.as_of:
            status, period_end = "TRIALING", trial_end
        else:
            transitions.append(("TRIALING", "ACTIVE", trial_end, "TRIAL_END"))
            status = "ACTIVE"
            period_start = trial_end
            # Monthly invoices from trial end up to now.
            k = 0
            while True:
                pe = period_start + timedelta(days=30)
                inv_at = period_start
                last = pe > p.as_of
                paid = not (last and outcome in ("past_due", "grace"))
                if outcome == "expired" and k >= 2:
                    transitions.append(("ACTIVE", "CANCELED", inv_at, "CANCEL"))
                    transitions.append(("CANCELED", "EXPIRED", inv_at + timedelta(days=30), "EXPIRY"))
                    status = "EXPIRED"
                    canceled_at = inv_at
                    break
                inv_id = uuid7_at(inv_at, f"inv:{sid}:{k}")
                price = PLAN_PRICE[plan]
                tax = round(price * 0.1)
                inv_status = "PAID" if paid else "ISSUED"
                o.w(
                    "subscription",
                    "invoices",
                    {
                        "id": inv_id,
                        "subscriber_type": stype,
                        "subscriber_id": sid,
                        "subscription_id": sub_id,
                        "invoice_number": f"SEED-{p.name}-{hashlib.sha1(inv_id.encode()).hexdigest()[:10].upper()}",
                        "status": inv_status,
                        "period_start": _iso(period_start),
                        "period_end": _iso(pe),
                        "subtotal_minor": price,
                        "tax_minor": tax,
                        "total_minor": price + tax,
                        "currency": "USD",
                        "issued_at": _iso(inv_at),
                        "due_at": _iso(inv_at + timedelta(days=7)),
                        "paid_at": _iso(inv_at + timedelta(minutes=3)) if paid else None,
                        "created_at": _iso(inv_at),
                        "updated_at": _iso(inv_at),
                    },
                )
                o.w(
                    "subscription",
                    "invoice_lines",
                    {
                        "id": uuid7_at(inv_at, f"line:{inv_id}"),
                        "invoice_id": inv_id,
                        "feature_key": "plan",
                        "description": f"{plan} monthly",
                        "quantity": 1,
                        "unit_price_minor": price,
                        "amount_minor": price,
                        "source_usage_key": "plan",
                        "created_at": _iso(inv_at),
                        "updated_at": _iso(inv_at),
                    },
                )
                order_code += 1
                att_status = "SUCCEEDED" if paid else "FAILED"
                o.w(
                    "subscription",
                    "payment_attempts",
                    {
                        "id": uuid7_at(inv_at, f"pay:{inv_id}"),
                        "invoice_id": inv_id,
                        "provider": "CARD",
                        "order_code": order_code,
                        "payment_method_id": pm_id,
                        "amount_minor": price + tax,
                        "currency": "USD",
                        "status": att_status,
                        "failure_code": None
                        if paid
                        else ("card_declined" if last4 == "0002" else "insufficient_funds"),
                        "idempotency_key": uuid7_at(inv_at, f"payidem:{inv_id}"),
                        "actor_user_id": payer,
                        "settled_at": _iso(inv_at + timedelta(minutes=3)) if paid else None,
                        "created_at": _iso(inv_at),
                        "updated_at": _iso(inv_at),
                    },
                )
                o.w(
                    "subscription",
                    "payment_simulator_events",
                    {
                        "id": uuid7_at(inv_at, f"sim:{inv_id}"),
                        "invoice_id": inv_id,
                        "event_key": uuid7_at(inv_at, f"simkey:{inv_id}"),
                        "simulated_status": att_status,
                        "simulated_at": _iso(inv_at + timedelta(minutes=3)),
                        "reason_code": None if paid else "SEED_DECLINE",
                        "created_at": _iso(inv_at),
                    },
                )
                stats["invoices"] += 1
                if not paid:
                    transitions.append(("ACTIVE", "PAST_DUE", inv_at + timedelta(days=1), "DUNNING"))
                    status = "PAST_DUE"
                    if outcome == "grace":
                        transitions.append(("PAST_DUE", "GRACE", inv_at + timedelta(days=3), "DUNNING"))
                        status = "GRACE"
                        grace_until = inv_at + timedelta(days=10)
                elif k > 0:
                    transitions.append(("ACTIVE", "ACTIVE", inv_at, "RENEWAL"))
                if last:
                    period_end = pe
                    break
                period_start = pe
                k += 1
            if outcome == "canceled_end" and status == "ACTIVE":
                cancel_at_end = True
                canceled_at = p.as_of - timedelta(days=r.randint(1, 20))
                transitions.append(("ACTIVE", "ACTIVE", canceled_at, "CANCEL"))
        if status == "EXPIRED":
            period_end = (canceled_at or start) + timedelta(days=30)
            period_start = canceled_at or start
        o.w(
            "subscription",
            "subscriptions",
            {
                "id": sub_id,
                "subscriber_type": stype,
                "subscriber_id": sid,
                "plan_version_id": PLAN_VERSION_IDS[plan],
                "status": status,
                "grace_until": _iso(grace_until) if grace_until else None,
                "started_at": _iso(start),
                "current_period_start": _iso(period_start),
                "current_period_end": _iso(period_end),
                "cancel_at_period_end": cancel_at_end,
                "canceled_at": _iso(canceled_at) if canceled_at else None,
                "trial_end": _iso(trial_end),
                "next_transition_at": _iso(period_end) if status not in ("EXPIRED", "CANCELED") else None,
                "created_at": _iso(start),
                "updated_at": _iso(transitions[-1][2]),
            },
        )
        for k, (fr, to, at, cause) in enumerate(transitions):
            o.w(
                "subscription",
                "subscription_transitions",
                {
                    "id": uuid7_at(at, f"tr:{sub_id}:{k}"),
                    "subscription_id": sub_id,
                    "from_status": fr or None,
                    "to_status": to,
                    "effective_at": _iso(at),
                    "cause": cause,
                    "event_id": uuid7_at(at, f"trev:{sub_id}:{k}"),
                    "actor_user_id": payer,
                    "created_at": _iso(at),
                },
            )
        stats["subscriptions"] += 1
        if status in ("TRIALING", "ACTIVE", "PAST_DUE", "GRACE"):
            for feat, (allowed, limit) in ENTITLEMENTS[plan].items():
                o.w(
                    "subscription",
                    "entitlement_snapshots",
                    {
                        "id": uuid7_at(start, f"ent:{sid}:{feat}"),
                        "subscriber_type": stype,
                        "subscriber_id": sid,
                        "feature_key": feat,
                        "allowed": allowed,
                        "hard_limit": limit,
                        "effective_from": _iso(start),
                        "policy_version": 1,
                        "source_subscription_id": sub_id,
                        "created_at": _iso(start),
                        "updated_at": _iso(start),
                    },
                )
            mstart = p.as_of.replace(day=1, hour=0, minute=0, second=0, microsecond=0)
            mend = (mstart + timedelta(days=32)).replace(day=1)
            for feat in ("ai.tokens_month", "upload.storage_mb_month"):
                allowed, limit = ENTITLEMENTS[plan].get(feat, (False, 0))
                if not allowed:
                    continue
                consumed = int(limit * r.choice([0.05, 0.2, 0.5, 0.8, 0.97, 1.0]))
                o.w(
                    "subscription",
                    "usage_periods",
                    {
                        "id": uuid7_at(mstart, f"up:{sid}:{feat}"),
                        "subscriber_type": stype,
                        "subscriber_id": sid,
                        "feature_key": feat,
                        "period_start": _iso(mstart),
                        "period_end": _iso(mend),
                        "consumed": consumed,
                        "reserved": 0,
                        "hard_limit": limit,
                        "counter_version": 1,
                        "created_at": _iso(mstart),
                        "updated_at": _iso(mstart),
                    },
                )


# ------------------------------------------------------------------------ driver
def run(w: World, out: Path, chunk_messages: int = 400_000, stickers: bool = False) -> dict[str, Any]:
    from .stickers import StickerIndex

    # Opt-in (--stickers): sticker replies shift the RNG stream and turn ids, so an
    # already-loaded profile must not be re-materialized with them (use
    # `stickers seed-messages` there). Needs `worldseed stickers fetch` first.
    sticker_index = StickerIndex.load(out.parent / "stickers") if stickers else None
    building = out / "operational.building"
    if building.exists():
        shutil.rmtree(building)  # a previous interrupted materialize; it is always rebuilt from world + journal
    o = Out(building)
    stats: Counter[str] = Counter()
    identity_rows(w, o)
    subscription_rows(w, o, stats)
    elig = Eligibility(w)
    plans_all = {pl["id"]: pl for pl in read_rows(out / "plan", "sessions")}
    # Chunk communities so each pass holds ≈ chunk_messages generated turns.
    comm_load: Counter[int] = Counter()
    for pl in plans_all.values():
        comm_load[pl["community_idx"]] += pl["n_turns"]
    chunks: list[set[int]] = []
    cur: set[int] = set()
    acc = 0
    for cidx in sorted(comm_load):
        cur.add(cidx)
        acc += comm_load[cidx]
        if acc >= chunk_messages:
            chunks.append(cur)
            cur, acc = set(), 0
    if cur:
        chunks.append(cur)
    ch_stats: dict[str, dict[str, Any]] = {}
    for chunk in chunks:
        gen = {row["session_id"]: row for row in iter_journal(out / "gen") if row.get("community_idx") in chunk}
        plans = {sid: pl for sid, pl in plans_all.items() if pl["community_idx"] in chunk}
        by_ch: dict[str, dict[str, dict[str, Any]]] = defaultdict(dict)
        for sid, pl in plans.items():
            by_ch[pl["channel_id"]][sid] = pl
        notif: list[dict[str, Any]] = []
        for ch_id, pl_map in by_ch.items():
            messaging_rows(w, o, pl_map, gen, [w.channels[ch_id]], elig, stats, ch_stats, notif, sticker_index)
        if notif:
            notification_rows(w, o, notif, elig, stats)
        elig._cache.clear()
        stats["chunks"] += 1
    notification_static_rows(w, o, stats)
    community_rows(w, o, ch_stats)
    files = o.close()
    manifest = {
        "generator": GENERATOR_VERSION,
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
    return manifest


def iter_table(out: Path, schema: str, table: str) -> Iterator[dict[str, Any]]:
    yield from read_rows(out / "operational" / schema, table)
