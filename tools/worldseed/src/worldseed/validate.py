"""Read-only integrity checks of a loaded seed in a LOCAL Postgres container.

Each check is one SQL count of violations; zero means healthy. Cross-schema
references have no foreign keys (services own their schemas), so orphans can
only be found this way. Checks that look across the whole database also see
real (non-seed) rows; that is intended: a seed must never leave the database
inconsistent for the services that read it.
"""

from __future__ import annotations

from dataclasses import dataclass
from typing import Any

from .core import SEED_ISSUER
from .load import Target

USER = "SELECT 1 FROM identity.user_profiles u WHERE u.id = {col}"
CHANNEL = (
    "SELECT 1 FROM community.channels c WHERE c.id = {col} UNION ALL "
    "SELECT 1 FROM messaging.direct_conversations d WHERE d.id = {col}"
)


@dataclass(frozen=True)
class Check:
    name: str
    sql: str
    blocking: bool = True  # informational checks report but never fail the run


CHECKS: tuple[Check, ...] = (
    # cross-schema references (no FK can catch these)
    Check(
        "membership_user_missing",
        f"SELECT count(*) FROM community.community_memberships m WHERE NOT EXISTS ({USER.format(col='m.user_id')})",
    ),
    Check(
        "message_author_missing",
        f"SELECT count(*) FROM messaging.messages m WHERE NOT EXISTS ({USER.format(col='m.author_user_id')})",
    ),
    Check(
        "message_channel_missing",
        f"SELECT count(*) FROM messaging.messages m WHERE m.channel_id IS NOT NULL "
        f"AND NOT EXISTS ({CHANNEL.format(col='m.channel_id')})",
    ),
    Check(
        "message_community_mismatch",
        "SELECT count(*) FROM messaging.messages m JOIN community.channels c ON c.id = m.channel_id "
        "WHERE m.community_id IS DISTINCT FROM c.community_id",
    ),
    Check(
        "read_cursor_user_missing",
        f"SELECT count(*) FROM messaging.read_cursors r WHERE NOT EXISTS ({USER.format(col='r.user_id')})",
    ),
    Check(
        "notification_recipient_missing",
        f"SELECT count(*) FROM notification.notifications n "
        f"WHERE NOT EXISTS ({USER.format(col='n.recipient_user_id')})",
    ),
    Check(
        "subscription_subscriber_missing",
        f"SELECT count(*) FROM subscription.subscriptions s WHERE "
        f"(s.subscriber_type = 'USER' AND NOT EXISTS ({USER.format(col='s.subscriber_id')})) OR "
        "(s.subscriber_type = 'COMMUNITY' AND NOT EXISTS "
        "(SELECT 1 FROM community.communities c WHERE c.id = s.subscriber_id))",
    ),
    # temporal ACL: an author posted in a community channel while a member
    Check(
        "message_author_not_member_at_time",
        "SELECT count(*) FROM messaging.messages m WHERE m.community_id IS NOT NULL AND m.kind <> 'SYSTEM' "
        "AND NOT EXISTS (SELECT 1 FROM community.community_memberships cm WHERE cm.community_id = m.community_id "
        "AND cm.user_id = m.author_user_id AND cm.joined_at <= m.created_at "
        "AND (cm.left_at IS NULL OR cm.left_at >= m.created_at))",
    ),
    # counters and projections
    Check(
        "channel_sequence_behind",
        "SELECT count(*) FROM messaging.channel_sequences s WHERE s.last_seq < "
        "(SELECT coalesce(max(m.channel_seq), 0) FROM messaging.messages m WHERE m.channel_id = s.channel_id)",
    ),
    Check(
        "thread_reply_count_mismatch",
        # Messaging increments reply_count on send and never decrements it on delete.
        "SELECT count(*) FROM messaging.threads t WHERE t.reply_count <> (SELECT count(*) FROM messaging.messages m "
        "WHERE m.thread_root_message_id = t.root_message_id AND m.id <> t.root_message_id)",
    ),
    Check(
        "reaction_count_mismatch",
        "SELECT count(*) FROM messaging.message_reaction_counts rc WHERE rc.count <> (SELECT count(*) "
        "FROM messaging.message_reactions r WHERE r.message_id = rc.message_id AND r.emoji_key = rc.emoji_key "
        "AND r.active)",
    ),
    Check(
        "invoice_total_mismatch",
        "SELECT count(*) FROM subscription.invoices i WHERE i.subtotal_minor <> "
        "(SELECT coalesce(sum(l.amount_minor), 0) "
        "FROM subscription.invoice_lines l WHERE l.invoice_id = i.id) AND EXISTS "
        "(SELECT 1 FROM subscription.invoice_lines l WHERE l.invoice_id = i.id)",
    ),
    # informational
    Check(
        "seed_profiles_unbound",
        f"SELECT count(*) FROM identity.user_profiles WHERE oidc_issuer = '{SEED_ISSUER}'",
        blocking=False,
    ),
)


def run_checks(t: Target, checks: tuple[Check, ...] = CHECKS) -> dict[str, Any]:
    results: dict[str, int] = {}
    for c in checks:
        results[c.name] = int(t.query(c.sql)[0][0])
    failed = sorted(c.name for c in checks if c.blocking and results[c.name])
    return {"checks": results, "failed": failed, "ok": not failed}
