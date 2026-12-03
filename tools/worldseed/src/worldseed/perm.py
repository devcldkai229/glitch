"""Port of Community's permission evaluator (services/community/internal/domain/role).

Bit 0 is the leftmost bit of bit(128). PermissionSet is a Python int where
permission n is stored at integer bit (127 - n), so `format(v, '0128b')` is
exactly the Postgres bit(128) literal.
"""

from __future__ import annotations

from dataclasses import dataclass, field
from datetime import datetime

WIDTH = 128
VIEW_CHANNEL, READ_HISTORY, SEND_MESSAGES, SEND_IN_THREADS, CREATE_THREADS = 0, 1, 2, 3, 4
ADD_REACTIONS, ATTACH_FILES, EMBED_LINKS, MENTION_EVERYONE, MANAGE_MESSAGES = 5, 6, 7, 8, 9
MANAGE_THREADS, CREATE_INVITE, MANAGE_INVITES, CHANGE_NICKNAME, MANAGE_NICKNAMES = 10, 11, 12, 13, 14
MODERATE_MEMBERS, KICK_MEMBERS, BAN_MEMBERS, MANAGE_MEMBERS, MANAGE_CHANNELS = 15, 16, 17, 18, 19
MANAGE_ROLES, MANAGE_COMMUNITY, VIEW_AUDIT_LOG, START_LIVE, ADMINISTRATOR = 20, 21, 22, 23, 24
CONNECT_VOICE, SPEAK, STREAM, SHARE_SCREEN, PUBLISH_GLINTS = 25, 26, 30, 31, 32


def ps(*bits: int) -> int:
    v = 0
    for b in bits:
        v |= 1 << (WIDTH - 1 - b)
    return v


def has(v: int, bit: int) -> bool:
    return bool(v & (1 << (WIDTH - 1 - bit)))


def bitstring(v: int) -> str:
    return format(v, f"0{WIDTH}b")


ALL_BITS = ps(*range(25))
EVERYONE_DEFAULT_ALLOW = ps(
    VIEW_CHANNEL,
    READ_HISTORY,
    SEND_MESSAGES,
    SEND_IN_THREADS,
    CREATE_THREADS,
    ADD_REACTIONS,
    ATTACH_FILES,
    EMBED_LINKS,
    CREATE_INVITE,
    CHANGE_NICKNAME,
)
MODERATOR_ALLOW = ps(
    MANAGE_MESSAGES,
    MANAGE_THREADS,
    MODERATE_MEMBERS,
    KICK_MEMBERS,
    VIEW_AUDIT_LOG,
    MANAGE_NICKNAMES,
    MENTION_EVERYONE,
    MANAGE_INVITES,
)
ADMIN_ALLOW = ps(ADMINISTRATOR)
# Bits Community added after the world format froze (GL-ADR-032 voice, GL-ADR-038 Glints);
# role.EveryoneDefaultAllow grants them, so the materializer ORs them into @everyone.
EVERYONE_LATER_ALLOW = ps(CONNECT_VOICE, SPEAK, STREAM, SHARE_SCREEN, PUBLISH_GLINTS)
ARCHIVE_STRIP = ps(
    SEND_MESSAGES,
    SEND_IN_THREADS,
    CREATE_THREADS,
    ADD_REACTIONS,
    ATTACH_FILES,
    EMBED_LINKS,
    MENTION_EVERYONE,
    MANAGE_MESSAGES,
    MANAGE_THREADS,
    START_LIVE,
)
MUTE_STRIP = ps(SEND_MESSAGES, SEND_IN_THREADS, ADD_REACTIONS, START_LIVE)


@dataclass(frozen=True)
class Role:
    id: str
    allow: int
    deny: int = 0
    is_default: bool = False


@dataclass(frozen=True)
class Override:
    principal_type: str  # ROLE | MEMBER
    principal_id: str
    allow: int = 0
    deny: int = 0


@dataclass
class ChannelEval:
    id: str
    community_id: str
    visibility: str
    state: str
    channel_type: str


@dataclass
class EffectiveInput:
    owner_user_id: str
    user_id: str
    membership_id: str
    member_status: str
    community_id: str
    community_state: str
    roles: list[Role]
    now: datetime
    banned_until: datetime | None = None
    muted_until: datetime | None = None
    channel: ChannelEval | None = None
    overrides: list[Override] = field(default_factory=list)


def evaluate(inp: EffectiveInput) -> tuple[int, bool]:
    """Returns (bits, ok); ok=False is a deny (same semantics as role.EvaluateEffective)."""
    if not inp.user_id or inp.member_status != "ACTIVE":
        return 0, False
    if inp.banned_until is not None and inp.banned_until > inp.now:
        return 0, False
    if inp.community_state != "ACTIVE":
        return 0, False

    is_owner = bool(inp.owner_user_id) and inp.owner_user_id == inp.user_id
    if is_owner:
        bits = ALL_BITS
    else:
        allow = deny = 0
        for r in inp.roles:
            allow |= r.allow
            deny |= r.deny
        bits = allow & ~deny
        if has(bits, ADMINISTRATOR):
            bits = ALL_BITS

    ch = inp.channel
    if ch is not None:
        if ch.community_id != inp.community_id or ch.state == "DELETED":
            return 0, False
        if has(bits, ADMINISTRATOR):
            if not is_owner:
                bits = ALL_BITS
        else:
            role_ids = {r.id for r in inp.roles}
            everyone_id = next((r.id for r in inp.roles if r.is_default), "")
            e_allow = e_deny = r_allow = r_deny = m_allow = m_deny = 0
            has_everyone = has_member = view_from_override = False
            for o in inp.overrides:
                if o.principal_type == "ROLE":
                    if everyone_id and o.principal_id == everyone_id:
                        e_allow, e_deny, has_everyone = o.allow, o.deny, True
                        view_from_override |= has(o.allow, VIEW_CHANNEL)
                    elif o.principal_id in role_ids:
                        r_allow |= o.allow
                        r_deny |= o.deny
                        view_from_override |= has(o.allow, VIEW_CHANNEL)
                elif o.principal_type == "MEMBER" and o.principal_id == inp.membership_id:
                    m_allow, m_deny, has_member = o.allow, o.deny, True
                    view_from_override |= has(o.allow, VIEW_CHANNEL)
            if has_everyone:
                bits = (bits & ~e_deny) | e_allow
            if r_allow or r_deny:
                bits = (bits & ~r_deny) | r_allow
            if has_member:
                bits = (bits & ~m_deny) | m_allow
            if ch.visibility == "PRIVATE":
                if not has(bits, VIEW_CHANNEL) or not view_from_override:
                    return 0, False
            elif ch.visibility in ("INHERIT", "PUBLIC"):
                if not has(bits, VIEW_CHANNEL):
                    return 0, False
            else:
                return 0, False

        if ch.channel_type == "ANNOUNCEMENT" and not has(bits, MANAGE_MESSAGES):
            explicit_send = False
            for o in inp.overrides:
                if not has(o.allow, SEND_MESSAGES):
                    continue
                if (o.principal_type == "MEMBER" and o.principal_id == inp.membership_id) or (
                    o.principal_type == "ROLE" and any(r.id == o.principal_id for r in inp.roles)
                ):
                    explicit_send = True
            if not explicit_send:
                bits &= ~ps(SEND_MESSAGES)

    if ch is not None and ch.state == "ARCHIVED":
        bits &= ~ARCHIVE_STRIP
    if inp.muted_until is not None and inp.muted_until > inp.now:
        bits &= ~MUTE_STRIP
    return bits, True
