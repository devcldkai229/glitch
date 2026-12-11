# ruff: noqa: E501 - SQL text reads better unwrapped
"""Datasets for recommendation and user modelling, from the local database.

`rec_community` (which community to join), `rec_friend` (people you may know),
`user_outcome` (will this person be active / pay next month) and
`notification_open` (is a notification read within the hour). All synthetic:
they prove that a pipeline learns, splits and serves; they do not predict how
real members behave."""

from __future__ import annotations

import bisect
import json
import random
from collections import defaultdict
from collections.abc import Callable
from itertools import accumulate
from pathlib import Path
from typing import Any

from .load import Target
from .shards import read_rows

Log = Callable[[str], None]
SEED = 20261211
NEGATIVES = 4
CUT_DAYS = 30  # user_outcome: features before the cut, labels after it


def community_table(root: Path, names: list[str]) -> dict[str, dict[str, Any]]:
    out: dict[str, dict[str, Any]] = {}
    for name in names:
        for c in read_rows(root / name / "world", "communities"):
            if c["state"] == "ACTIVE":
                fields = {k: c[k] for k in ("id", "name", "description", "topic", "lang")}
                out[c["id"]] = {**fields, "idx": len(out)}
    return out


def rec_community(
    home: Path, t: Target, users: dict[str, Any], communities: dict[str, dict[str, Any]], log: Log
) -> dict[str, Any]:
    """One row per join: the community joined and NEGATIVES popular ones of the same language never joined."""
    from .train_export import SPLITS, Sets, stream, write_side

    out = Sets(home, "rec_community")
    joined: dict[str, set[int]] = defaultdict(set)
    joins: list[tuple[int, str, int]] = []
    for u, c, at in stream(
        t,
        "select user_id, community_id, extract(epoch from joined_at)::bigint from community.community_memberships "
        "where status='ACTIVE' and joined_at is not null",
    ):
        if u in users and c in communities:
            n = int(communities[c]["idx"])
            joined[u].add(n)
            joins.append((int(at), u, n))
    joins.sort()
    public = {
        x[0] for x in stream(t, "select id from community.communities where visibility='PUBLIC' and state='ACTIVE'")
    }
    c1, c2 = joins[int(len(joins) * 0.8)][0], joins[int(len(joins) * 0.9)][0]
    size: dict[int, int] = defaultdict(int)
    for ts, _, n in joins:
        size[n] += ts < c1  # popularity known at training time only
    pools: dict[str, tuple[list[int], list[float]]] = {}
    for lang in {str(c["lang"]) for c in communities.values()}:
        ids = [int(c["idx"]) for c in communities.values() if c["lang"] == lang and c["id"] in public]
        pools[lang] = (ids, list(accumulate((size[i] + 1) ** 0.75 for i in ids)))
    rows = ({**c, "members_at_cut": size[int(c["idx"])], "public": c["id"] in public} for c in communities.values())
    write_side(home / "rec_community", "communities", rows)
    write_side(home / "rec_community", "users", users.values())
    r = random.Random(SEED)
    by_idx = list(communities.values())
    for ts, u, n in joins:
        lang = str(by_idx[n]["lang"])
        ids, cum = pools[lang]
        bad: set[int] = set()
        for _ in range(NEGATIVES * 5):
            if len(bad) == NEGATIVES or not ids:
                break
            x = ids[min(len(ids) - 1, bisect.bisect_left(cum, r.random() * cum[-1]))]
            if x not in joined[u]:
                bad.add(x)
        split = SPLITS[0 if ts < c1 else 1 if ts < c2 else 2]
        out.add(split, {"user": u, "ts": ts, "pos": n, "neg": sorted(bad)})
    res = out.close()
    res["time_cuts"] = [c1, c2]
    log("rec_community written")
    return res


def rec_friend(home: Path, t: Target, users: dict[str, Any], log: Log, positives: int = 700_000) -> dict[str, Any]:
    """Pairs with a label; features are computed on the friendships and joins known before the training cut."""
    from .train_export import SPLITS, Sets, stream

    out = Sets(home, "rec_friend")
    place = {u: i for i, u in enumerate(users)}
    ids = list(users)
    edges = []
    for lo, hi, at in stream(
        t,
        "select user_low_id, user_high_id, extract(epoch from accepted_at)::bigint from identity.friendships where status='ACCEPTED'",
    ):
        if lo in place and hi in place:
            edges.append((int(at), place[lo], place[hi]))
    edges.sort()
    c1, c2 = edges[int(len(edges) * 0.8)][0], edges[int(len(edges) * 0.9)][0]
    friends: dict[int, set[int]] = defaultdict(set)  # known at the cut: features
    later: dict[int, set[int]] = defaultdict(set)  # every other friendship: never a negative
    for ts, a, b in edges:
        side = friends if ts < c1 else later
        side[a].add(b)
        side[b].add(a)
    teams: list[list[int]] = []
    mine: dict[int, set[int]] = defaultdict(set)
    number: dict[str, int] = {}
    for u, c in stream(
        t,
        "select user_id, community_id from community.community_memberships where status='ACTIVE' "
        f"and joined_at < to_timestamp({c1})",
    ):
        if u in place:
            n = number.setdefault(c, len(number))
            if n == len(teams):
                teams.append([])
            teams[n].append(place[u])
            mine[place[u]].add(n)
    r = random.Random(SEED)

    def row(a: int, b: int, label: int, ts: int) -> dict[str, Any]:
        ua, ub = users[ids[a]], users[ids[b]]
        return {
            "a": ids[a],
            "b": ids[b],
            "label": label,
            "ts": ts,
            "mutual_friends": len(friends[a] & friends[b]),
            "common_communities": len(mine[a] & mine[b]),
            "common_interests": len(set(ua["interests"]) & set(ub["interests"])),
            "same_lang": ua["lang"] == ub["lang"],
            "same_age_band": ua["age_band"] == ub["age_band"],
            "friends_a": len(friends[a]),
            "friends_b": len(friends[b]),
        }

    share = positives / max(1, len(edges))
    for ts, a, b in edges:
        if r.random() > share:
            continue
        split = SPLITS[0 if ts < c1 else 1 if ts < c2 else 2]
        out.add(split, row(a, b, 1, ts), "label")
        for k in range(2):  # one hard negative (shares a community) and one friend of a friend or stranger
            near = list(friends[a])
            if k == 0 and mine[a]:
                x = r.choice(teams[r.choice(sorted(mine[a]))])
            else:
                # Some friends of friends who are still not friends, or mutual friends would give the label away.
                hop = list(friends[r.choice(near)]) if near and r.random() < 0.35 else []
                x = r.choice(hop) if hop else r.randrange(len(ids))
            if x == a or x in friends[a] or x in later[a]:
                continue
            out.add(split, row(a, x, 0, ts), "label")
    res = out.close()
    res["time_cuts"] = [c1, c2]
    log("rec_friend written")
    return res


def _outcome_sql() -> str:
    cut = f"(now() - interval '{CUT_DAYS} days')"
    return f"""
    select row_to_json(q) from (
      with msg as (
        select author_user_id u,
          count(*) filter (where created_at < {cut} and created_at >= {cut} - interval '30 days') m30,
          count(*) filter (where created_at < {cut} and created_at >= {cut} - interval '90 days') m90,
          count(distinct channel_id) filter (where created_at < {cut} and created_at >= {cut} - interval '90 days') ch90,
          extract(day from {cut} - max(created_at) filter (where created_at < {cut}))::int since,
          count(*) filter (where created_at >= {cut}) after
        from messaging.messages group by 1),
      com as (select user_id u, count(*) n from community.community_memberships where status='ACTIVE' and joined_at < {cut} group by 1),
      rct as (select user_id u, count(*) filter (where created_at < {cut}) n, count(*) filter (where created_at >= {cut}) after from publishing.glint_reactions group by 1),
      fol as (select follower_id u, count(*) n from identity.user_follows where created_at < {cut} group by 1),
      fr as (select u, count(*) n from (select user_low_id u from identity.friendships where accepted_at < {cut} union all select user_high_id from identity.friendships where accepted_at < {cut}) f group by 1),
      top as (select user_id u, count(*) filter (where created_at < {cut}) n, coalesce(sum(amount_vnd) filter (where created_at < {cut}), 0) vnd,
                count(*) filter (where created_at >= {cut}) after from commerce.topup_orders where state='PAID' group by 1),
      sub as (select distinct subscriber_id u from subscription.subscriptions where created_at < {cut})
      select p.id as user, extract(day from {cut} - p.created_at)::int as age_days, coalesce(msg.m30,0) msg_30d, coalesce(msg.m90,0) msg_90d,
        coalesce(msg.ch90,0) channels_90d, msg.since as days_since_msg, coalesce(com.n,0) communities, coalesce(rct.n,0) reactions,
        coalesce(fol.n,0) follows, coalesce(fr.n,0) friends, coalesce(top.n,0) topups, coalesce(top.vnd,0)::bigint topup_vnd,
        sub.u is not null as subscriber,
        coalesce(msg.after,0) > 0 as active_next, coalesce(msg.after,0) as msg_next, coalesce(rct.after,0) as reactions_next,
        coalesce(top.after,0) > 0 as pays_next
      from identity.user_profiles p left join msg on msg.u=p.id left join com on com.u=p.id left join rct on rct.u=p.id
        left join fol on fol.u=p.id left join fr on fr.u=p.id left join top on top.u=p.id left join sub on sub.u=p.id
      where p.status='ACTIVE' and p.created_at < {cut}) q"""


def user_outcome(home: Path, t: Target, users: dict[str, Any], log: Log) -> dict[str, Any]:
    from .train_export import Sets, split_of, stream

    out = Sets(home, "user_outcome")
    for (line,) in stream(t, " ".join(_outcome_sql().split())):
        row = json.loads(line)
        u = users.get(row["user"])
        if u:
            more = {"lang": u["lang"], "age_band": u["age_band"], "interests": u["interests"]}
            out.add(split_of(row["user"]), {**row, **more}, "active_next", "pays_next", "subscriber")
    log("user_outcome written")
    return out.close()


def notification_open(home: Path, t: Target, users: dict[str, Any], log: Log) -> dict[str, Any]:
    from .train_export import SPLITS, Sets, stream

    out = Sets(home, "notification_open")
    base = "notification.notifications where state in ('READ','DELIVERED') and created_at < now() - interval '1 day'"
    q = t.query(
        "select percentile_disc(array[0.8,0.9]) within group (order by extract(epoch from created_at)::bigint) from "
        + base
    )[0][0]
    cuts = [int(x) for x in q.strip("{}").split(",")]
    for u, kind, ts, hour, dow, wait in stream(
        t,
        "select recipient_user_id, notification_type, extract(epoch from created_at)::bigint, extract(hour from created_at)::int, "
        f"extract(dow from created_at)::int, coalesce(extract(epoch from read_at - created_at)::bigint, -1) from {base}",
    ):
        if u not in users:
            continue
        seconds = int(wait)
        row = {"user": u, "type": kind, "ts": int(ts), "hour_utc": int(hour), "dow": int(dow), "read_after_s": seconds}
        out.add(
            SPLITS[bisect.bisect_left(cuts, int(ts))],
            {**row, "opened_1h": 0 <= seconds <= 3600, "opened_24h": 0 <= seconds <= 86400},
            "type",
            "opened_1h",
            "opened_24h",
        )
    res = out.close()
    res["time_cuts"] = cuts
    log("notification_open written")
    return res
