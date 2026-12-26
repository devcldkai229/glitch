"""World allocator: deterministic people, communities, channels, roles and
memberships over time, plus message budgets and the fictional fact ledger.

Pure function of the profile (seed, as_of, targets). Generator-only metadata
(origin, age band, occupation, voice) never becomes a database column.
"""

from __future__ import annotations

import math
from dataclasses import asdict, dataclass, field
from datetime import datetime, timedelta
from pathlib import Path
from typing import Any

from . import lexicon as lx
from . import perm
from .core import Profile, largest_remainder, load_json, rng, uuid7_at
from .shards import read_rows, write_all

SIZE_RANGES = {"tiny": (3, 20), "small": (20, 100), "medium": (100, 500), "large": (500, 3000), "huge": (3000, 8000)}
CHANNEL_RANGES = {"tiny": (3, 5), "small": (4, 9), "medium": (7, 16), "large": (12, 30), "huge": (25, 50)}
FREE_MEMBER_LIMIT, PRO_MEMBER_LIMIT = 500, 50000
FREE_CHANNEL_MAX, PRO_CHANNEL_MAX = 100, 500
FREE_OWNED_MAX, PLUS_OWNED_MAX = 5, 50
ROLE_CAP, OVERRIDE_CAP, PIN_CAP = 250, 100, 50


@dataclass
class User:
    idx: int
    id: str
    handle: str
    display_name: str
    first_name: str
    origin: str
    faker_locale: str
    locale: str
    tz: str
    write_lang: str
    age_band: str
    occupation: str
    voice: dict[str, str]
    activity: float
    status: str
    visibility: str
    created_at: str
    interests: list[str]
    avatar_seed: str | None
    plan: str = "FREE"
    gender: str = "x"


@dataclass
class RoleDef:
    id: str
    name: str
    allow: int
    deny: int
    is_default: bool
    priority: int
    color: str | None
    kind: str


@dataclass
class Channel:
    id: str
    community_idx: int
    category_id: str | None
    name: str
    slug: str
    channel_type: str
    visibility: str
    state: str
    topic: str
    position: float
    created_at: str
    archived_at: str | None
    budget: int = 0
    overrides: list[dict[str, Any]] = field(default_factory=list)
    slowmode_seconds: int | None = None
    nsfw: bool = False
    retention_days: int | None = None
    kind: str = "general"  # general | topic | offtopic | announcement | live | private | stress


@dataclass
class Community:
    idx: int
    id: str
    slug: str
    name: str
    description: str
    topic: str
    topics2: list[str]
    lang: str  # vi | en | bilingual | ja | ko | zh | th | es
    size: str
    plan: str  # COMMUNITY_FREE | COMMUNITY_PRO
    owner_idx: int
    visibility: str
    join_policy: str
    state: str
    created_at: str
    archived_at: str | None
    deleted_at: str | None
    member_limit: int
    ai_enabled: bool
    ai_disabled_channel_ids: list[str]
    rules: list[str]
    concept_id: str
    tz: str
    roles: list[RoleDef] = field(default_factory=list)
    categories: list[dict[str, Any]] = field(default_factory=list)
    channel_ids: list[str] = field(default_factory=list)
    stress: str | None = None
    culture: dict[str, Any] = field(default_factory=dict)


@dataclass
class Membership:
    id: str
    community_idx: int
    user_idx: int
    status: str
    joined_at: str | None
    left_at: str | None
    banned_until: str | None
    muted_until: str | None
    nickname: str | None
    grants: list[dict[str, Any]]
    invited_by_idx: int | None


@dataclass
class Fact:
    id: str
    community_idx: int
    channel_id: str
    kind: str
    lang: str
    statement: str
    answer: str
    keyword: str
    effective_at: str
    supersedes: str | None = None


def _iso(ts: datetime) -> str:
    return ts.isoformat().replace("+00:00", "Z")


def _ts(s: str) -> datetime:
    return datetime.fromisoformat(s.replace("Z", "+00:00"))


class World:
    def __init__(self, profile: Profile) -> None:
        self.p = profile
        self.users: list[User] = []
        self.communities: list[Community] = []
        self.channels: dict[str, Channel] = {}
        self.memberships: list[Membership] = []
        self.facts: list[Fact] = []
        self.report: dict[str, Any] = {}
        # Handles and slugs other loaded worlds already use (X profiles only; M stays byte-identical).
        self.taken_handles: set[str] = set()
        self.taken_slugs: set[str] = set()

    # ---------------------------------------------------------------- users
    def build_users(self) -> None:
        p = self.p
        dist = load_json("configs/distributions.json")
        styles = load_json("corpus/personas/style_profiles.json")
        topics = [t["topic_key_proposed"] for t in load_json("corpus/topics/catalog.json")["topics"]]
        n = p.t("users")
        origin_counts = largest_remainder(n, {k: float(v) for k, v in dist["user_origin_pct"].items()})
        bands = {b["id"]: b["weight"] for b in styles["age_bands"]}
        dims = styles["voice_dimensions"]
        handles: set[str] = set(self.taken_handles)
        idx = 0
        r0 = rng(p.seed, "users", "order")
        order = [o for o, c in origin_counts.items() for _ in range(c)]
        r0.shuffle(order)
        span = (p.as_of - timedelta(days=14)) - (p.start - timedelta(days=180))
        for origin in order:
            r = rng(p.seed, "user", idx)
            loc_choices = lx.ORIGINS[origin]
            fl, ui_locale, tzs, _w = r.choices(loc_choices, weights=[c[3] for c in loc_choices], k=1)[0]
            if origin == "VN" and r.random() < 0.15:
                ui_locale = "en"
            full, first, gender = lx.locale_name(r, fl)
            if r.random() < 0.06 and origin == "VN":
                full = r.choice(lx.VN_NICKNAMES)
            if origin == "other_or_edge" and r.random() < 0.3:
                full = (
                    r.choice(
                        [
                            full + " 🌙",
                            "x" * 1 if r.random() < 0.2 else full.upper(),
                            (full + " ") * 3,
                            full[:1],
                            "  " + full + "  ",
                        ]
                    ).strip()
                    or "X"
                )
            display = full[:100]
            base = lx.handle_base(full)
            h = base[:28]
            if len(h) < 3:
                h = (h + "_user")[:28]
            k = 1
            while h in handles:
                h = (
                    f"{base[:24]}{r.randint(1, 9999)}"
                    if k < 5
                    else f"{base[:18]}_{p.name.lower() if p.composed else ''}{idx}"
                )
                k += 1
            handles.add(h)
            band = r.choices(list(bands), weights=list(bands.values()), k=1)[0]
            occ_table = lx.OCCUPATIONS if ui_locale == "vi" or origin == "VN" else lx.OCCUPATIONS_EN
            voice = {d: r.choice(v) for d, v in dims.items()}
            if origin != "VN":
                voice["diacritics"] = "standard"
            # Activity: ~40% lurkers, heavy tail so ~5% write ~60% of messages.
            u = r.random()
            activity = 0.0 if u < 0.40 else (r.paretovariate(1.05) if u > 0.95 else r.uniform(0.2, 1.6))
            st = r.random()
            status = (
                "ACTIVE"
                if st < 0.97
                else "DELETION_PENDING"
                if st < 0.98
                else "DELETED"
                if st < 0.99
                else "SUSPENDED"
                if st < 0.995
                else "DEACTIVATED"
            )
            vis = r.choices(["PUBLIC", "PRIVATE", "UNLISTED"], weights=[75, 15, 10], k=1)[0]
            created = (p.start - timedelta(days=180)) + span * (r.random() ** 0.8)
            n_int = r.randint(3, 8)
            interests = r.sample(topics, n_int)
            user_id = uuid7_at(created, f"{p.seed}:user:{idx}")
            self.users.append(
                User(
                    idx=idx,
                    id=user_id,
                    handle=h,
                    display_name=display,
                    first_name=first[:40],
                    origin=origin,
                    faker_locale=fl,
                    locale=ui_locale,
                    tz=r.choice(tzs),
                    write_lang=lx.WRITING_LANG.get(fl, "vi" if fl == "vi_VN" else "en"),
                    age_band=band,
                    occupation=r.choice(occ_table[band]),
                    voice=voice,
                    activity=round(activity, 4),
                    status=status,
                    visibility=vis,
                    created_at=_iso(created),
                    interests=interests,
                    avatar_seed=r.choice(lx.AVATAR_SEEDS) if r.random() < 0.6 else None,
                    gender=gender,
                )
            )
            idx += 1  # noqa: SIM113 - frozen: world ids depend on this order

    # ---------------------------------------------------------- communities
    def build_communities(self) -> None:
        p = self.p
        dist = load_json("configs/distributions.json")
        catalog = load_json("corpus/topics/catalog.json")["topics"]
        by_group: dict[str, list[str]] = {}
        for t in catalog:
            by_group.setdefault(t["group"], []).append(t["topic_key_proposed"])
        n = p.t("communities")
        m_counts = dist["topic_community_primary_counts_M"]
        group_counts = largest_remainder(n, {k: float(v) for k, v in m_counts.items()})
        size_m = dist["community_size_counts_M"]
        size_counts = largest_remainder(n, {k: float(v) for k, v in size_m.items()})
        if n < 100:  # S: no huge, keep at most one large
            size_counts["tiny"] += size_counts.pop("huge", 0)
            size_counts["huge"] = 0
        lang_counts = largest_remainder(n, {k: float(v) for k, v in dist["community_language_pct"].items()})
        concepts = [
            __import__("json").loads(line)
            for line in (Path(__file__).resolve().parents[2] / "corpus/community_concepts.jsonl")
            .read_text(encoding="utf8")
            .splitlines()
            if line.strip()
        ]
        r = rng(p.seed, "communities")
        topic_seq: list[str] = []
        for g, c in group_counts.items():
            ts = by_group[g]
            topic_seq += [ts[i % len(ts)] for i in range(c)]  # every topic gets primary communities
        r.shuffle(topic_seq)
        sizes = [s for s, c in size_counts.items() for _ in range(c)]
        r.shuffle(sizes)
        langs = [lg for lg, c in lang_counts.items() for _ in range(c)]
        r.shuffle(langs)
        other_langs = ["ja", "ko", "zh", "th", "es"]
        slugs: set[str] = set(self.taken_slugs)
        span = (p.as_of - timedelta(days=10)) - (p.start - timedelta(days=120))
        for i in range(n):
            rc = rng(p.seed, "community", i)
            topic = topic_seq[i]
            size = sizes[i]
            lang = (
                langs[i]
                if langs[i] in ("vi", "en", "bilingual")
                else rc.choice(["vi", "en"] if p.composed else other_langs)
            )
            same = [c for c in concepts if c["topic_key_proposed"] == topic]
            concept = rc.choice(same) if same else rc.choice(concepts)
            # Bigger communities tend to be older.
            age_bias = {"tiny": 0.6, "small": 0.8, "medium": 1.2, "large": 1.6, "huge": 2.2}[size]
            created = (p.start - timedelta(days=120)) + span * (rc.random() ** age_bias)
            name, desc = _fallback_name(rc, topic, lang, concept, i)
            slug = lx.slugify(name, 60)
            if len(slug) < 2:
                slug = f"c-{i}"
            base = slug
            while slug in slugs:
                slug = f"{base[:52]}-{rc.randint(2, 999)}"
            slugs.add(slug)
            plan = "COMMUNITY_PRO" if size in ("large", "huge") or rc.random() < 0.05 else "COMMUNITY_FREE"
            st = rc.random()
            state = "ACTIVE" if st < 0.96 else "ARCHIVED" if st < 0.98 else "DELETING" if st < 0.99 else "DELETED"
            if size in ("large", "huge"):
                state = "ACTIVE"
            archived_at = deleted_at = None
            if state != "ACTIVE":
                t_end = created + (p.as_of - created) * rc.uniform(0.5, 0.95)
                archived_at = _iso(t_end) if state == "ARCHIVED" else None
                deleted_at = _iso(t_end) if state in ("DELETED",) else None
                if state == "DELETING":
                    archived_at = None
            tz = (
                "Asia/Ho_Chi_Minh"
                if lang in ("vi", "bilingual")
                else {
                    "ja": "Asia/Tokyo",
                    "ko": "Asia/Seoul",
                    "zh": "Asia/Shanghai",
                    "th": "Asia/Bangkok",
                    "es": "Europe/Madrid",
                }.get(lang, rc.choice(["America/New_York", "Europe/London", "Asia/Singapore"]))
            )
            ai = rc.random() < 0.40 and state == "ACTIVE"
            subs = [t for t in rc.sample([c["topic_key_proposed"] for c in catalog], 2) if t != topic]
            self.communities.append(
                Community(
                    idx=i,
                    id=uuid7_at(created, f"{p.seed}:community:{i}"),
                    slug=slug,
                    name=name[:140],
                    description=desc,
                    topic=topic,
                    topics2=subs[: rc.randint(0, 2)],
                    lang=lang,
                    size=size,
                    plan=plan,
                    owner_idx=-1,
                    visibility=rc.choices(["PUBLIC", "PRIVATE", "UNLISTED"], weights=[60, 25, 15], k=1)[0],
                    join_policy=rc.choices(["OPEN", "APPROVAL", "INVITE_ONLY"], weights=[55, 30, 15], k=1)[0],
                    state=state,
                    created_at=_iso(created),
                    archived_at=archived_at,
                    deleted_at=deleted_at,
                    member_limit=PRO_MEMBER_LIMIT if plan == "COMMUNITY_PRO" else FREE_MEMBER_LIMIT,
                    ai_enabled=ai,
                    ai_disabled_channel_ids=[],
                    rules=[],
                    concept_id=concept["concept_id"],
                    tz=tz,
                )
            )
        # Stress cases (exactly one each, Pro, active).
        pro = [
            c
            for c in self.communities
            if c.plan == "COMMUNITY_PRO" and c.state == "ACTIVE" and c.size in ("large", "huge")
        ]
        if len(pro) >= 2 and n >= 1000:  # stress caps only in M/L-sized worlds
            pro[0].stress = "channels_500"
            pro[1].stress = "roles_250"

    # ---------------------------------------------------------------- owners
    def assign_owners(self) -> None:
        r = rng(self.p.seed, "owners")
        eligible = [u for u in self.users if u.status == "ACTIVE"]
        owned: dict[int, int] = {}
        # A few power owners on Plus, the rest within the Free quota.
        power = r.sample(eligible, max(1, len(eligible) // 400))
        for u in power:
            u.plan = "PLUS"
        for c in self.communities:
            lang_ok = [
                u
                for u in (power if r.random() < 0.15 else eligible)
                if (u.write_lang == "vi") == (c.lang in ("vi", "bilingual"))
            ] or eligible
            for _ in range(50):
                u = r.choice(lang_ok)
                cap = PLUS_OWNED_MAX if u.plan == "PLUS" else FREE_OWNED_MAX
                if owned.get(u.idx, 0) < cap and _ts(u.created_at) < _ts(c.created_at):
                    break
            else:
                u = r.choice([x for x in eligible if _ts(x.created_at) < _ts(c.created_at)] or eligible)
                u.plan = "PLUS"
            owned[u.idx] = owned.get(u.idx, 0) + 1
            c.owner_idx = u.idx
        # Extra Plus subscribers who own nothing (~8% users).
        for u in eligible:
            if u.plan == "FREE" and rng(self.p.seed, "plus", u.idx).random() < 0.075:
                u.plan = "PLUS"

    # ----------------------------------------------------- roles & channels
    def build_structure(self) -> None:
        p = self.p
        target_channels = p.t("channels")
        weights: dict[str, float] = {}
        for c in self.communities:
            lo, hi = CHANNEL_RANGES[c.size]
            weights[str(c.idx)] = (lo + hi) / 2
        stress_extra = sum(1 for c in self.communities if c.stress == "channels_500")
        budget = largest_remainder(max(len(self.communities) * 3, target_channels - stress_extra * 500), weights)
        for c in self.communities:
            rc = rng(p.seed, "structure", c.idx)
            cap = PRO_CHANNEL_MAX if c.plan == "COMMUNITY_PRO" else FREE_CHANNEL_MAX
            n_ch = 500 if c.stress == "channels_500" else max(3, min(cap, budget[str(c.idx)]))
            created = _ts(c.created_at)
            vi = c.lang in ("vi", "bilingual")
            # Roles
            everyone = RoleDef(
                uuid7_at(created, f"role:{c.id}:everyone"),
                "@everyone",
                perm.EVERYONE_DEFAULT_ALLOW,
                0,
                True,
                0,
                None,
                "everyone",
            )
            roles = [
                everyone,
                RoleDef(
                    uuid7_at(created, f"role:{c.id}:admin"),
                    "Quản trị viên" if vi else "Admin",
                    perm.ADMIN_ALLOW,
                    0,
                    False,
                    90,
                    "#E74C3C",
                    "admin",
                ),
                RoleDef(
                    uuid7_at(created, f"role:{c.id}:mod"),
                    "Điều hành" if vi else "Moderator",
                    perm.MODERATOR_ALLOW,
                    0,
                    False,
                    80,
                    "#3498DB",
                    "mod",
                ),
            ]
            custom_names = (
                [
                    "Thành viên lâu năm",
                    "Ban tổ chức",
                    "Người mới",
                    "Cộng tác viên",
                    "Mentor",
                    "Hội viên VIP",
                    "Nhóm nội dung",
                    "Khách mời",
                ]
                if vi
                else ["Regular", "Organizer", "Newcomer", "Contributor", "Mentor", "Supporter", "Content team", "Guest"]
            )
            n_custom = (
                248
                if c.stress == "roles_250"
                else rc.randint(0, {"tiny": 1, "small": 3, "medium": 5, "large": 7, "huge": 8}[c.size])
            )
            for k in range(n_custom):
                if c.stress == "roles_250":
                    nm = f"Lớp {k // 26 + 1}{chr(65 + k % 26)}" if vi else f"Cohort {k // 26 + 1}{chr(65 + k % 26)}"
                else:
                    nm = custom_names[k % len(custom_names)]
                deny = perm.ps(perm.ATTACH_FILES) if nm in ("Người mới", "Newcomer", "Khách mời", "Guest") else 0
                allow = perm.ps(perm.CREATE_INVITE, perm.MENTION_EVERYONE) if nm in ("Ban tổ chức", "Organizer") else 0
                roles.append(
                    RoleDef(
                        uuid7_at(created, f"role:{c.id}:c{k}"),
                        nm[:100],
                        allow,
                        deny,
                        False,
                        10 + (k % 60),
                        rc.choice(["#1ABC9C", "#9B59B6", "#F1C40F", "#E67E22", "#2ECC71", None]),
                        "custom",
                    )
                )
            c.roles = roles
            # Categories
            cat_names = (
                ["Chung", "Chủ đề", "Giải trí", "Ban điều hành", "Sự kiện", "Lưu trữ"]
                if vi
                else ["General", "Topics", "Off-topic", "Staff", "Events", "Archive"]
            )
            n_cat = 1 if n_ch <= 4 else min(len(cat_names), 2 + n_ch // 8) if c.stress != "channels_500" else 6
            cats = []
            for k in range(n_cat):
                cats.append(
                    {
                        "id": uuid7_at(created, f"cat:{c.id}:{k}"),
                        "name": cat_names[k],
                        "position": float(k + 1),
                        "state": "ACTIVE" if k < 5 or rc.random() < 0.5 else "ARCHIVED",
                    }
                )
            c.categories = cats
            # Channels
            topic_word = c.topic.split(".")[-1]
            base_names = (
                [
                    "chung",
                    "hoi-dap",
                    "chia-se",
                    "ngoai-le",
                    "thong-bao",
                    "su-kien",
                    "goc-anh",
                    "tai-lieu",
                    "tim-dong-doi",
                    "review",
                    "cafe-chem-gio",
                    "meme",
                    "gioi-thieu",
                    f"{topic_word}-talk",
                    "kinh-nghiem",
                    "du-an",
                    "tuyen-thanh-vien",
                    "giai-tri",
                    "nhac",
                    "phim",
                ]
                if vi
                else [
                    "general",
                    "help",
                    "share",
                    "off-topic",
                    "announcements",
                    "events",
                    "photos",
                    "resources",
                    "lfg",
                    "reviews",
                    "random",
                    "memes",
                    "introductions",
                    f"{topic_word}-talk",
                    "tips",
                    "projects",
                    "jobs",
                    "music",
                    "movies",
                    "showcase",
                ]
            )
            used: set[str] = set()
            chans: list[Channel] = []
            private_roles = [x for x in roles if x.kind in ("mod", "custom")]
            for k in range(n_ch):
                if c.stress == "channels_500":
                    nm = f"{'kenh' if vi else 'room'}-{base_names[k % len(base_names)]}-{k // len(base_names) + 1}"
                else:
                    nm = (
                        base_names[k]
                        if k < len(base_names)
                        else f"{base_names[k % len(base_names)]}-{k // len(base_names) + 1}"
                    )
                slug = lx.slugify(nm, 80)
                while slug in used:
                    slug = f"{slug}-{k}"
                used.add(slug)
                kind = (
                    "general"
                    if k == 0
                    else "announcement"
                    if nm.startswith(("thong-bao", "announcements"))
                    else "topic"
                )
                ctype = "ANNOUNCEMENT" if kind == "announcement" else "TEXT"
                if k > 2 and rc.random() < 0.012:
                    ctype, kind = "LIVE", "live"
                vis = "INHERIT"
                overrides: list[dict[str, Any]] = []
                if k > 0 and kind == "topic" and rc.random() < 0.30 and private_roles:
                    vis, kind = "PRIVATE", "private"
                    allowed_role = rc.choice(private_roles)
                    overrides = [
                        {
                            "principal_type": "ROLE",
                            "principal_id": everyone.id,
                            "allow": 0,
                            "deny": perm.ps(perm.VIEW_CHANNEL),
                        },
                        {
                            "principal_type": "ROLE",
                            "principal_id": allowed_role.id,
                            "allow": perm.ps(
                                perm.VIEW_CHANNEL, perm.READ_HISTORY, perm.SEND_MESSAGES, perm.ADD_REACTIONS
                            ),
                            "deny": 0,
                        },
                    ]
                    if allowed_role.kind != "mod":
                        mod = next(x for x in roles if x.kind == "mod")
                        overrides.append(
                            {
                                "principal_type": "ROLE",
                                "principal_id": mod.id,
                                "allow": perm.ps(perm.VIEW_CHANNEL, perm.READ_HISTORY, perm.SEND_MESSAGES),
                                "deny": 0,
                            }
                        )
                st = rc.random()
                state = "ACTIVE" if st < 0.93 or k == 0 else "ARCHIVED" if st < 0.98 else "DELETED"
                ch_created = (
                    created + timedelta(minutes=k) if k < 3 else created + (p.as_of - created) * rc.uniform(0, 0.6)
                )
                archived_at = (
                    _iso(ch_created + (p.as_of - ch_created) * rc.uniform(0.4, 0.9)) if state != "ACTIVE" else None
                )
                cat = cats[0]["id"] if k < 3 or len(cats) == 1 else cats[1 + (k % (len(cats) - 1))]["id"]
                chans.append(
                    Channel(
                        id=uuid7_at(ch_created, f"channel:{c.id}:{k}"),
                        community_idx=c.idx,
                        category_id=str(cat),
                        name=nm[:100],
                        slug=slug,
                        channel_type=ctype,
                        visibility=vis,
                        state=state,
                        topic="" if rc.random() < 0.5 else "",  # noqa: RUF034 - the draw keeps the RNG stream
                        position=float(k + 1),
                        created_at=_iso(ch_created),
                        archived_at=archived_at,
                        overrides=overrides,
                        slowmode_seconds=rc.choice([5, 10, 30, 60]) if rc.random() < 0.05 else None,
                        nsfw=rc.random() < 0.01,
                        retention_days=rc.choice([30, 90, 365]) if rc.random() < 0.02 else None,
                        kind=kind,
                    )
                )
            for ch in chans:
                self.channels[ch.id] = ch
            c.channel_ids = [ch.id for ch in chans]
            if c.ai_enabled and rc.random() < 0.2:
                privs = [ch.id for ch in chans if ch.visibility == "PRIVATE"] or [chans[-1].id]
                c.ai_disabled_channel_ids = privs[:1]

    # ----------------------------------------------------------- memberships
    def build_memberships(self) -> None:
        p = self.p
        target = p.t("memberships")
        raw: dict[str, float] = {}
        for c in self.communities:
            lo, hi = SIZE_RANGES[c.size]
            rc = rng(p.seed, "msize", c.idx)
            raw[str(c.idx)] = math.exp(rc.uniform(math.log(lo), math.log(hi)))
        sizes = largest_remainder(target, raw)
        pools: dict[str, list[User]] = {"vi": [], "en": [], "other": []}
        by_topic: dict[tuple[str, str], list[User]] = {}
        for u in self.users:
            g = "vi" if u.write_lang == "vi" else "en" if u.write_lang == "en" else "other"
            pools[g].append(u)
            for t in u.interests:
                by_topic.setdefault((g, t), []).append(u)
        for c in self.communities:
            rc = rng(p.seed, "members", c.idx)
            limit = c.member_limit
            n = max(3, min(sizes[str(c.idx)], len(self.users) - 1))
            if c.plan == "COMMUNITY_FREE":
                n = min(n, int(limit * 1.08))  # some non-active statuses on top of 500 active
            g_main = "vi" if c.lang in ("vi", "bilingual") else "en" if c.lang == "en" else "other"
            chosen: dict[int, User] = {c.owner_idx: self.users[c.owner_idx]}
            created = _ts(c.created_at)
            attempts = 0
            while len(chosen) < n and attempts < n * 6:
                attempts += 1
                u_r = rc.random()
                g = g_main if u_r < 0.85 else rc.choice(["vi", "en", "other"])
                if c.lang == "bilingual" and rc.random() < 0.35:
                    g = "en"
                topical = by_topic.get((g, c.topic), [])
                pool = topical if topical and rc.random() < 0.65 else pools[g]
                if not pool:
                    continue
                u = rc.choice(pool)
                if u.idx in chosen or (u.status == "DELETED" and rc.random() < 0.5):
                    continue
                chosen[u.idx] = u
            end = _ts(c.deleted_at or c.archived_at or p.as_of.isoformat())
            active = 0
            for u in chosen.values():
                is_owner = u.idx == c.owner_idx
                rm = rng(p.seed, "m", c.idx, u.idx)
                j_lo = max(created, _ts(u.created_at))
                if j_lo >= end:
                    j_lo = created
                joined = created if is_owner else j_lo + (end - j_lo) * (rm.random() ** 1.4)
                s = rm.random()
                status = "ACTIVE"
                if not is_owner:
                    status = (
                        "ACTIVE"
                        if s < 0.86
                        else "LEFT"
                        if s < 0.93
                        else "KICKED"
                        if s < 0.94
                        else "BANNED"
                        if s < 0.95
                        else "PENDING"
                        if s < 0.98 and c.join_policy == "APPROVAL"
                        else "INVITED"
                        if s < 0.99
                        else "ACTIVE"
                    )
                if status == "ACTIVE" and active >= limit:
                    status = "LEFT"
                if status == "ACTIVE":
                    active += 1
                left_at = banned_until = muted = None
                joined_at: str | None = _iso(joined)
                if status in ("LEFT", "KICKED", "BANNED"):
                    left_at = _iso(joined + (end - joined) * rm.uniform(0.2, 0.9))
                    if status == "BANNED":
                        banned_until = None if rm.random() < 0.6 else _iso(p.as_of + timedelta(days=rm.randint(7, 120)))
                if status in ("PENDING", "INVITED"):
                    joined_at = None
                if status == "ACTIVE" and rm.random() < 0.01:
                    muted = _iso(p.as_of + timedelta(days=rm.randint(1, 10)))
                nick = None
                if rm.random() < 0.10 and u.write_lang == "vi":
                    nick = rm.choice(lx.VN_NICKNAMES)
                self.memberships.append(
                    Membership(
                        id=uuid7_at(joined, f"membership:{c.id}:{u.id}"),
                        community_idx=c.idx,
                        user_idx=u.idx,
                        status=status,
                        joined_at=joined_at,
                        left_at=left_at,
                        banned_until=banned_until,
                        muted_until=muted,
                        nickname=nick,
                        grants=[],
                        invited_by_idx=c.owner_idx if c.join_policy == "INVITE_ONLY" and not is_owner else None,
                    )
                )
        self._grant_roles()

    def _grant_roles(self) -> None:
        p = self.p
        by_comm: dict[int, list[Membership]] = {}
        for m in self.memberships:
            by_comm.setdefault(m.community_idx, []).append(m)
        for c in self.communities:
            rc = rng(p.seed, "grants", c.idx)
            ms = [
                m for m in by_comm.get(c.idx, []) if m.status == "ACTIVE" and m.user_idx != c.owner_idx and m.joined_at
            ]
            if not ms:
                continue
            admin = next(r for r in c.roles if r.kind == "admin")
            mod = next(r for r in c.roles if r.kind == "mod")
            customs = [r for r in c.roles if r.kind == "custom"]
            n_admin = 1 if len(ms) > 10 and rc.random() < 0.6 else 0
            n_mod = max(1 if len(ms) > 15 else 0, len(ms) // 200)
            picks = rc.sample(ms, min(len(ms), n_admin + n_mod))
            for i, m in enumerate(picks):
                role = admin if i < n_admin else mod
                ga = _ts(m.joined_at) + timedelta(days=rc.randint(1, 60))  # type: ignore[arg-type]
                ga = min(ga, p.as_of - timedelta(hours=1))
                m.grants.append({"role_id": role.id, "granted_at": _iso(ga), "expires_at": None})
            for role in customs:
                k = max(1, int(len(ms) * rc.uniform(0.02, 0.25))) if c.stress != "roles_250" else rc.randint(1, 5)
                for m in rc.sample(ms, min(k, len(ms))):
                    if any(g["role_id"] == role.id for g in m.grants):
                        continue
                    ga = min(_ts(m.joined_at) + timedelta(days=rc.randint(0, 90)), p.as_of - timedelta(hours=1))  # type: ignore[arg-type]
                    exp = None
                    if rc.random() < 0.08:
                        exp = _iso(ga + timedelta(days=rc.randint(7, 120)))
                    m.grants.append({"role_id": role.id, "granted_at": _iso(ga), "expires_at": exp})
        # Override stress: one private channel with 100 overrides (MEMBER principals).
        for c in self.communities:
            if c.stress != "channels_500":
                continue
            members = [m for m in by_comm.get(c.idx, []) if m.status == "ACTIVE"]
            priv = next((self.channels[i] for i in c.channel_ids if self.channels[i].visibility == "PRIVATE"), None)
            if priv and members:
                room = OVERRIDE_CAP - len(priv.overrides)
                for m in members[:room]:
                    priv.overrides.append(
                        {
                            "principal_type": "MEMBER",
                            "principal_id": m.id,
                            "allow": perm.ps(perm.VIEW_CHANNEL, perm.READ_HISTORY, perm.SEND_MESSAGES),
                            "deny": 0,
                        }
                    )
                priv.kind = "stress"
            break

    # ------------------------------------------------------ message budgets
    def allocate_budgets(self) -> None:
        p = self.p
        total = p.t("messages")
        hot_min = 50_000 if total >= 1_000_000 else max(500, total // 20)
        w: dict[str, float] = {}
        act_members: dict[int, int] = {}
        for m in self.memberships:
            if m.status == "ACTIVE":
                act_members[m.community_idx] = act_members.get(m.community_idx, 0) + 1
        for ch in self.channels.values():
            c = self.communities[ch.community_idx]
            if ch.channel_type == "LIVE" or c.state in ("DELETED",) or ch.state == "DELETED":
                w[ch.id] = 0.0
                continue
            rc = rng(p.seed, "budget", ch.id)
            kind_f = {
                "general": 3.0,
                "topic": 1.0,
                "private": 0.6,
                "announcement": 0.15,
                "stress": 1.0,
                "offtopic": 1.2,
            }.get(ch.kind, 1.0)
            w[ch.id] = max(0.0, (act_members.get(c.idx, 1) ** 0.85) * kind_f * math.exp(rc.gauss(0, 1.1)))
        # ~30% of channels stay under 20 messages.
        live = [k for k, v in w.items() if v > 0]
        r = rng(p.seed, "budget", "quiet")
        quiet = set(r.sample(live, int(len(self.channels) * 0.30))) if len(live) > 10 else set()
        # Hot channels: general channels of the biggest communities.
        gen = sorted(
            (ch for ch in self.channels.values() if ch.kind == "general" and w.get(ch.id, 0) > 0),
            key=lambda ch: act_members.get(ch.community_idx, 0),
            reverse=True,
        )
        hot = [ch.id for ch in gen[:3]]
        quiet -= set(hot)
        quiet_budget = {k: r.randint(0, 19) for k in quiet}
        hot_budget = {k: hot_min + r.randint(0, hot_min // 5) for k in hot}
        others = {k: v for k, v in w.items() if v > 0 and k not in quiet and k not in hot}
        floor = 20
        rest = total - sum(quiet_budget.values()) - sum(hot_budget.values()) - floor * len(others)
        split = largest_remainder(max(0, rest), others)
        for ch in self.channels.values():
            if ch.id in quiet_budget:
                ch.budget = quiet_budget[ch.id]
            elif ch.id in hot_budget:
                ch.budget = hot_budget[ch.id]
            elif ch.id in others:
                ch.budget = floor + split.get(ch.id, 0)
            else:
                ch.budget = 0
        # Top 1% share is reported, not forced.
        self.report["hot_channels"] = hot

    # ---------------------------------------------------------------- facts
    def build_facts(self) -> None:
        p = self.p
        n_target = max(60, p.t("golden_questions") * 3)
        cand = [c for c in self.communities if c.ai_enabled and c.state == "ACTIVE"]
        r = rng(p.seed, "facts")
        r.shuffle(cand)
        i = 0
        while len(self.facts) < n_target and cand:
            c = cand[i % len(cand)]
            i += 1
            if i > len(cand) * 6:
                break
            chans = [
                self.channels[x]
                for x in c.channel_ids
                if self.channels[x].state == "ACTIVE"
                and self.channels[x].budget >= 30
                and self.channels[x].channel_type == "TEXT"
            ]
            if not chans:
                continue
            ch = r.choice(chans)
            vi = c.lang in ("vi", "bilingual")
            f = _make_fact(r, c, ch, vi, p, len(self.facts))
            self.facts.append(f)
            if r.random() < 0.15:  # superseding update later
                upd = _make_fact(r, c, ch, vi, p, len(self.facts), update_of=f)
                if upd:
                    self.facts.append(upd)

    # ----------------------------------------------------------------- io
    def build(self) -> World:
        self.build_users()
        self.build_communities()
        self.assign_owners()
        self.build_structure()
        self.build_memberships()
        self.allocate_budgets()
        self.build_facts()
        return self

    def save(self, out: Path) -> dict[str, Any]:
        d = out / "world"
        res = {
            "users": write_all(d, "users", (asdict(u) for u in self.users)),
            "communities": write_all(d, "communities", (_comm_dict(c) for c in self.communities)),
            "channels": write_all(d, "channels", (asdict(ch) for ch in self.channels.values())),
            "memberships": write_all(d, "memberships", (asdict(m) for m in self.memberships)),
            "facts": write_all(d, "facts", (asdict(f) for f in self.facts)),
        }
        return res

    @classmethod
    def load(cls, profile: Profile, out: Path) -> World:
        w = cls(profile)
        d = out / "world"
        w.users = [User(**r) for r in read_rows(d, "users")]
        for r in read_rows(d, "communities"):
            r["roles"] = [RoleDef(**x) for x in r["roles"]]
            w.communities.append(Community(**r))
        for r in read_rows(d, "channels"):
            ch = Channel(**r)
            w.channels[ch.id] = ch
        w.memberships = [Membership(**r) for r in read_rows(d, "memberships")]
        w.facts = [Fact(**r) for r in read_rows(d, "facts")]
        return w


def _comm_dict(c: Community) -> dict[str, Any]:
    d = asdict(c)
    return d


def _fallback_name(r: Any, topic: str, lang: str, concept: dict[str, Any], i: int) -> tuple[str, str]:
    """Deterministic name used until/unless the LLM profile replaces it."""
    tp = load_json(f"corpus/topics/{topic}.json")
    vi = lang in ("vi", "bilingual")
    subs = tp["subtopics"]["vi" if vi else "en"]
    sub = r.choice(subs)
    if vi:
        pattern = r.randrange(5)
        place = r.choice(lx.VN_PLACES)
        label = tp["label_vi"]
        name = [
            f"{r.choice(lx.GROUP_WORDS_VI)} {sub}",
            f"{label} {place}",
            f"{r.choice(lx.GROUP_WORDS_VI)} {label.lower()} {place}",
            f"{sub.capitalize()} cuối tuần",
            f"{concept['name']} {place}",
        ][pattern]
        desc = f"{concept['description_seed']} Thành viên chủ yếu ở {place}, nói chuyện {sub} và đủ thứ chuyện khác."
    else:
        label = tp["label_en"]
        pattern = r.randrange(4)
        name = [
            f"{sub.title()} {r.choice(lx.GROUP_WORDS_EN)}",
            f"The {label} {r.choice(lx.GROUP_WORDS_EN)}",
            f"{concept['name']}",
            f"Late Night {label}",
        ][pattern]
        desc = f"{concept['description_seed']} Friendly people, {sub}, and plenty of off-topic chat."
    return name[:140], desc


FACT_TEMPLATES_VI = [
    ("deadline", "Chốt nhé: hạn nộp {thing} là {day} {date}, trước {hour}.", "{day} {date}", "{date}"),
    (
        "meeting",
        "Buổi gặp mặt {thing} tổ chức lúc {hour} {day} {date} ở {place}.",
        "{hour} {day} {date} ở {place}",
        "{place}",
    ),
    ("price", "Phí tham gia {thing} là {price} mỗi người, đóng trước {date}.", "{price}", "{price}"),
    ("decision", "Cả nhóm thống nhất chọn {choice} cho {thing}.", "{choice}", "{choice}"),
]
FACT_TEMPLATES_EN = [
    ("deadline", "Final call: the {thing} deadline is {day} {date}, before {hour}.", "{day} {date}", "{date}"),
    (
        "meeting",
        "The {thing} meetup is at {hour} on {day} {date} at {place}.",
        "{hour} {day} {date} at {place}",
        "{place}",
    ),
    ("price", "Tickets for the {thing} are {price} per person, pay by {date}.", "{price}", "{price}"),
    ("decision", "We agreed to go with {choice} for the {thing}.", "{choice}", "{choice}"),
]
_THINGS_VI = [
    "báo cáo nhóm",
    "bài dự thi",
    "buổi offline",
    "giải giao lưu",
    "workshop",
    "chuyến dã ngoại",
    "buổi chiếu phim",
    "đơn đặt áo nhóm",
]
_THINGS_EN = [
    "group report",
    "photo contest",
    "meetup",
    "tournament",
    "workshop",
    "hike",
    "movie night",
    "team shirts order",
]
_PLACES = [
    "quán Mộc Cà Phê",
    "nhà văn hoá phường 7",
    "công viên Tao Đàn",
    "The Hub Coworking",
    "phòng 302",
    "quán Bún Chả Cô Ba",
    "Riverside Park",
    "Room B2",
    "Café Lumen",
    "the community hall",
]
_CHOICES = [
    "Discord cũ",
    "màu xanh navy",
    "phương án B",
    "Next.js",
    "giải đấu Swiss",
    "Đà Lạt",
    "option B",
    "navy blue",
    "Swiss format",
]
_DAYS_VI = ["thứ Hai", "thứ Ba", "thứ Tư", "thứ Năm", "thứ Sáu", "thứ Bảy", "Chủ nhật"]
_DAYS_EN = ["Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday", "Sunday"]


def _make_fact(r: Any, c: Community, ch: Channel, vi: bool, p: Profile, n: int, update_of: Fact | None = None) -> Fact:
    start = max(_ts(ch.created_at), p.start)
    eff = start + (p.as_of - start) * r.uniform(0.1, 0.97)
    if update_of is not None:
        base = _ts(update_of.effective_at)
        eff = base + (p.as_of - base) * r.uniform(0.2, 0.8)
    templates = FACT_TEMPLATES_VI if vi else FACT_TEMPLATES_EN
    kind = update_of.kind if update_of else r.choice(templates)[0]
    tpl = next(t for t in templates if t[0] == kind)
    from zoneinfo import ZoneInfo

    target_day = (eff + timedelta(days=r.randint(2, 12))).astimezone(ZoneInfo(c.tz))
    vals = {
        "thing": (r.choice(_THINGS_VI) if vi else r.choice(_THINGS_EN))
        if not update_of
        else update_of.statement.split("|")[0],
        "day": (_DAYS_VI if vi else _DAYS_EN)[target_day.weekday()],
        "date": target_day.strftime("%d/%m") if vi else target_day.strftime("%b %d"),
        "hour": r.choice(["19h", "19h30", "20h", "9h sáng", "14h"])
        if vi
        else r.choice(["7pm", "7:30pm", "8pm", "9am", "2pm"]),
        "place": r.choice(_PLACES),
        "price": r.choice(["150k", "200k", "250k", "50k", "300k"]) if vi else r.choice(["$15", "$20", "$25", "$10"]),
        "choice": r.choice(_CHOICES),
    }
    statement = tpl[1].format(**vals)
    return Fact(
        id=uuid7_at(eff, f"fact:{c.id}:{n}"),
        community_idx=c.idx,
        channel_id=ch.id,
        kind=kind,
        lang="vi" if vi else "en",
        statement=f"{vals['thing']}|{statement}",
        answer=tpl[2].format(**vals),
        keyword=tpl[3].format(**vals),
        effective_at=_iso(eff),
        supersedes=update_of.id if update_of else None,
    )
