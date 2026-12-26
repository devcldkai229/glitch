"""Backfill the Community discovery read models for seeded history (GL-ADR-033).

Seeded messages were COPY-loaded, so they never produced the events the
discovery consumer folds in. This rebuilds, for the last N days, exactly what
the consumer would have stored:

* community.discovery_activity_hourly (messages, replies, attachments, threads),
* community.discovery_authors_daily (HyperLogLog, same hash as the Go code),
* community.discovery_threads (public threads: title + counters only).

Only PUBLIC/ACTIVE communities and guest-visible, non-NSFW channels count (the
@everyone rule of role.GuestCanViewChannel, in SQL). Message bodies are never
read. Local seed tool only, like `load`: it writes derived rows for data it
loaded itself; the running services keep them current from events afterwards.
"""

from __future__ import annotations

from collections import defaultdict
from typing import Any

MASK = (1 << 64) - 1
HLL_P = 8
HLL_M = 1 << HLL_P
SALT = b"glitch-discovery-authors-v1"

# Guest-visible public channels: @everyone base has VIEW_CHANNEL (bit 0 =
# leftmost of bit(128)), the @everyone override does not deny it (or, for a
# PRIVATE channel, explicitly allows it). Same rule as role.GuestCanViewChannel.
PUBLIC_CHANNELS = """
    SELECT ch.id, ch.community_id
    FROM community.channels ch
    JOIN community.communities c ON c.id = ch.community_id
    JOIN community.community_roles er ON er.community_id = c.id AND er.is_default
    LEFT JOIN community.channel_permission_overrides o
           ON o.channel_id = ch.id AND o.principal_type = 'ROLE' AND o.principal_id = er.id
    WHERE c.visibility = 'PUBLIC' AND c.state = 'ACTIVE' AND c.deleted_at IS NULL
      AND ch.state = 'ACTIVE' AND NOT ch.nsfw
      AND (substring(er.allow_bits FROM 1 FOR 1) = B'1' OR substring(er.allow_bits FROM 25 FOR 1) = B'1')
      AND substring(er.deny_bits FROM 1 FOR 1) = B'0'
      AND (
        (ch.visibility IN ('INHERIT', 'PUBLIC')
           AND (o.deny_bits IS NULL OR substring(o.deny_bits FROM 1 FOR 1) = B'0'
                OR substring(o.allow_bits FROM 1 FOR 1) = B'1'))
        OR (ch.visibility = 'PRIVATE' AND o.allow_bits IS NOT NULL AND substring(o.allow_bits FROM 1 FOR 1) = B'1')
      )
"""


def _fnv1a64(data: bytes) -> int:
    h = 0xCBF29CE484222325
    for b in data:
        h ^= b
        h = (h * 0x100000001B3) & MASK
    return h


def _mix(z: int) -> int:
    z ^= z >> 30
    z = (z * 0xBF58476D1CE4E5B9) & MASK
    z ^= z >> 27
    z = (z * 0x94D049BB133111EB) & MASK
    z ^= z >> 31
    return z


def _clz64(x: int) -> int:
    return 64 - x.bit_length()


def hll_add(regs: bytearray, user_id: str) -> None:
    """Same sketch as services/community/internal/domain/discovery/hll.go."""
    h = _mix(_fnv1a64(SALT + bytes.fromhex(user_id.replace("-", ""))))
    idx = h >> (64 - HLL_P)
    w = ((h << HLL_P) & MASK) | (1 << (HLL_P - 1))
    rho = _clz64(w) + 1
    regs[idx] = max(regs[idx], rho)


def backfill(t: Any, days: int = 14) -> dict[str, int]:
    since = f"now() - interval '{int(days)} days'"
    pub = f"WITH pub AS ({PUBLIC_CHANNELS})"

    # Hourly counts per community (one aggregate over the window).
    hours = t.query(f"""{pub}
        SELECT m.community_id, date_trunc('hour', m.created_at) AS h,
               count(*), count(*) FILTER (WHERE m.thread_root_message_id IS NOT NULL),
               coalesce(sum(m.attachments_count), 0)
        FROM messaging.messages m JOIN pub ON pub.id = m.channel_id
        WHERE m.created_at >= {since} AND m.deleted_at IS NULL
        GROUP BY 1, 2""")
    threads_hourly = t.query(f"""{pub}
        SELECT th.community_id, date_trunc('hour', th.created_at), count(*)
        FROM messaging.threads th JOIN pub ON pub.id = th.channel_id
        WHERE th.created_at >= {since}
        GROUP BY 1, 2""")
    buckets: dict[tuple[str, str], list[int]] = defaultdict(lambda: [0, 0, 0, 0])
    for cid, h, msgs, replies, atts in hours:
        b = buckets[(cid, h)]
        b[0], b[1], b[2] = int(msgs), int(replies), int(atts)
    for cid, h, n in threads_hourly:
        buckets[(cid, h)][3] = int(n)

    # Distinct authors per community and day -> sketch (ids never stored).
    authors = t.query(f"""{pub}
        SELECT DISTINCT m.community_id, (m.created_at AT TIME ZONE 'UTC')::date, m.author_user_id
        FROM messaging.messages m JOIN pub ON pub.id = m.channel_id
        WHERE m.created_at >= {since} AND m.deleted_at IS NULL""")
    sketches: dict[tuple[str, str], bytearray] = {}
    for cid, day, uid in authors:
        regs = sketches.setdefault((cid, day), bytearray(HLL_M))
        hll_add(regs, uid)

    threads = t.query(f"""{pub}
        SELECT th.id, th.community_id, th.channel_id, th.root_message_id, th.created_by_user_id,
               replace(replace(th.name, E'\\t', ' '), E'\\n', ' '), th.reply_count, th.created_at,
               greatest(th.updated_at, th.created_at)
        FROM messaging.threads th JOIN pub ON pub.id = th.channel_id
        WHERE th.updated_at >= now() - interval '30 days' AND th.state <> 'LOCKED'""")

    def q(v: str) -> str:
        return "'" + v.replace("'", "''") + "'"

    stmts = ["BEGIN;"]
    rows = [f"({q(c)}::uuid, {q(h)}::timestamptz, {v[0]}, {v[1]}, {v[3]}, {v[2]})" for (c, h), v in buckets.items()]
    for i in range(0, len(rows), 500):
        stmts.append(
            "INSERT INTO community.discovery_activity_hourly AS a "
            "(community_id, bucket_hour, messages, thread_replies, threads_created, attachments) VALUES "
            + ",".join(rows[i : i + 500])
            + " ON CONFLICT (community_id, bucket_hour) DO UPDATE SET "
            "messages = GREATEST(a.messages, EXCLUDED.messages), thread_replies = GREATEST(a.thread_replies, EXCLUDED.thread_replies), "
            "threads_created = GREATEST(a.threads_created, EXCLUDED.threads_created), attachments = GREATEST(a.attachments, EXCLUDED.attachments);"
        )
    srows = [f"({q(c)}::uuid, {q(d)}::date, '\\x{bytes(r).hex()}'::bytea)" for (c, d), r in sketches.items()]
    for i in range(0, len(srows), 300):
        stmts.append(
            "INSERT INTO community.discovery_authors_daily AS s (community_id, day, hll) VALUES "
            + ",".join(srows[i : i + 300])
            + " ON CONFLICT (community_id, day) DO UPDATE SET hll = EXCLUDED.hll;"
        )
    trows = []
    for tid, cid, chid, root, by, name, rc, created, last in threads:
        root_v = f"{q(root)}::uuid" if root else "NULL"
        by_v = f"{q(by)}::uuid" if by else "NULL"
        trows.append(
            f"({q(tid)}::uuid, {q(cid)}::uuid, {q(chid)}::uuid, {root_v}, {by_v}, {q(name)}, {int(rc)}, "
            f"{q(created)}::timestamptz, {q(last)}::timestamptz)"
        )
    for i in range(0, len(trows), 300):
        stmts.append(
            "INSERT INTO community.discovery_threads (thread_id, community_id, channel_id, root_message_id, "
            "created_by_user_id, name, reply_count, created_at, last_activity_at) VALUES "
            + ",".join(trows[i : i + 300])
            + " ON CONFLICT (thread_id) DO UPDATE SET name = EXCLUDED.name, reply_count = EXCLUDED.reply_count, "
            "last_activity_at = GREATEST(community.discovery_threads.last_activity_at, EXCLUDED.last_activity_at);"
        )
    stmts.append("COMMIT;")
    t.script(iter(["\n".join(stmts).encode()]))
    return {"hour_buckets": len(rows), "author_sketches": len(srows), "public_threads": len(trows)}
