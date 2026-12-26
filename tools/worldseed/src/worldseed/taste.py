# ruff: noqa: E501 - SQL text reads better unwrapped
"""Behaviour a recommender or a safety model can learn from.

`glints`: TEXT Glints whose audience is chosen by taste (shared topic, follows,
language, how active people are) instead of at random, so "who reacts to what"
carries a signal. `abuse`: the model-written moderation samples placed as real
messages, with reports by other members, next to mistaken reports on ordinary
messages. Both are simulated; nothing is pushed or notified."""

from __future__ import annotations

import json
import random
from bisect import bisect_left
from collections.abc import Callable, Iterator
from datetime import UTC, datetime, timedelta
from itertools import accumulate
from pathlib import Path
from typing import Any

from . import composer, live, train_write
from .core import iso, rng
from .extras import REACTIONS, SEED, Copy, Person, new_id, people
from .load import Target

Log = Callable[[str], None]
REASON = {"spam": "SPAM", "insult": "HARASSMENT", "harassment": "HARASSMENT", "threat": "VIOLENCE"}


class Crowd:
    """Weighted draws with replacement; active people come up more often."""

    def __init__(self, idx: list[int], weight: list[float]) -> None:
        self.idx = idx
        self.cum = list(accumulate(weight[i] for i in idx))

    def draw(self, r: random.Random) -> int:
        return self.idx[min(len(self.idx) - 1, bisect_left(self.cum, r.random() * self.cum[-1]))]


def audience(
    r: random.Random, n: int, author: int, topical: Crowd | None, fans: list[int], same_lang: Crowd, everyone: int
) -> set[int]:
    """Up to n people: mostly the topic's crowd, then followers, then strangers."""
    out: set[int] = set()
    for _ in range(n):
        x = r.random()
        if x < 0.58 and topical is not None:
            who = topical.draw(r)
        elif x < 0.80 and fans:
            who = r.choice(fans)
        elif x < 0.95:
            who = same_lang.draw(r)
        else:
            who = r.randrange(everyone)
        if who != author:
            out.add(who)
    return out


def glints(t: Target, root: Path, log: Log, *, target: int, salt: str) -> dict[str, int]:
    from .train_export import stream  # here, because train_export is a heavier module

    by_id = people(root)
    folk: list[Person] = [by_id[k] for k in sorted(by_id)]
    place = {p.id: i for i, p in enumerate(folk)}
    del by_id
    r = rng(SEED, salt)
    weight = [r.lognormvariate(0, 1.1) for _ in folk]
    born = [datetime.fromisoformat(p.created_at.replace("Z", "+00:00")) for p in folk]
    groups: dict[tuple[str, str], list[int]] = {}
    tongue: dict[str, list[int]] = {}
    for i, p in enumerate(folk):
        tongue.setdefault(p.lang, []).append(i)
        for topic in p.interests:
            groups.setdefault((p.lang, topic), []).append(i)
    crowd = {k: Crowd(v, weight) for k, v in groups.items()}
    lang_crowd = {k: Crowd(v, weight) for k, v in tongue.items()}
    whole = Crowd(list(range(len(folk))), weight)
    followers: dict[int, list[int]] = {}
    for fan, idol in stream(t, "select follower_id, followee_id from identity.user_follows where state='ACCEPTED'"):
        if fan in place and idol in place:
            followers.setdefault(place[idol], []).append(place[fan])
    log(f"{len(folk)} people, {sum(map(len, followers.values()))} follow edges")
    posts = "id author_user_id origin_type format caption audience discoverable state published_at reaction_count comment_count synthetic created_at updated_at"
    c = Copy(
        t,
        [
            ("publishing.glints", posts.split()),
            ("publishing.glint_topics", ["glint_id", "topic_key"]),
            ("publishing.glint_comments", ["id", "glint_id", "author_user_id", "body", "created_at", "updated_at"]),
            ("publishing.glint_reactions", ["glint_id", "user_id", "reaction_key", "created_at"]),
            ("publishing.glint_bookmarks", ["user_id", "glint_id", "created_at"]),
        ],
    )
    now = datetime.now(UTC) - timedelta(minutes=5)
    seen: set[int] = set()
    done = dict.fromkeys(("glints", "comments", "reactions", "bookmarks"), 0)
    tries = 0
    while done["glints"] < target and tries < target * 4:
        tries += 1
        a = whole.draw(r)
        me = folk[a]
        topic = r.choice(me.interests) if me.interests else "lifestyle.daily"
        local = crowd.get((me.lang, topic))
        near = {(local or lang_crowd[me.lang]).draw(r) for _ in range(6)} - {a}
        cast = {"a": a} | dict(zip("bcdef", sorted(near), strict=False))
        turns = composer.compose(
            r,
            n=r.randint(1, 10),
            lang=me.lang,
            topic=topic,
            intent=r.choice(["sharing", "sharing", "discussion", "qa", "casual_life"]),
            speakers=[folk[i].speaker(k) for k, i in cast.items()],
        )
        if not turns or turns[0]["spam"]:
            continue
        first = turns[0]
        caption = first["t"]
        if len(caption) < 25 or hash(caption) in seen:  # a longer post instead of a repeated one
            caption = f"{caption}. {turns.pop(1)['t']}" if len(turns) > 1 else caption
        if len(caption) < 25 or hash(caption) in seen:
            continue
        seen.add(hash(caption))
        author = cast[first["s"]]
        since = max(born[author], now - timedelta(days=240))
        if since >= now:
            continue
        at = since + (now - since) * r.random() ** 0.6
        gid = new_id(at, r)
        comments = []
        ct = at
        for turn in turns[1:]:
            ct += timedelta(seconds=40 + r.expovariate(1 / 1500))
            if ct < now and not turn["spam"] and born[cast[turn["s"]]] < ct:
                comments.append((new_id(ct, r), gid, folk[cast[turn["s"]]].id, turn["t"], iso(ct), iso(ct)))
        n = min(1500, int(r.paretovariate(1.15) * 6.2)) if r.random() < 0.94 else 0
        crowd_here = audience(r, n, author, local, followers.get(author, []), lang_crowd[me.lang], len(folk))
        liked = []
        for i in sorted(crowd_here):
            rt = at + (now - at) * min(0.99, r.expovariate(8))
            if born[i] < rt:
                liked.append((folk[i].id, iso(rt)))
        public = r.random() < 0.82
        c.add(
            "publishing.glints", gid, folk[author].id, "PERSONAL", "TEXT", caption,
            "PUBLIC" if public else r.choice(["FOLLOWERS", "FRIENDS"]), public, "PUBLISHED", iso(at),
            len(liked), len(comments), True, iso(at), iso(at),
        )  # fmt: skip
        c.add("publishing.glint_topics", gid, topic.rsplit(".", 1)[-1])
        for x in comments:
            c.add("publishing.glint_comments", *x)
        for uid, when in liked:
            c.add("publishing.glint_reactions", gid, uid, r.choice(REACTIONS), when)
            if r.random() < 0.10:
                c.add("publishing.glint_bookmarks", uid, gid, when)
                done["bookmarks"] += 1
        done["glints"] += 1
        done["comments"] += len(comments)
        done["reactions"] += len(liked)
        if done["glints"] % 5_000 == 0:
            c.flush()
            if done["glints"] % 20_000 == 0:
                log(json.dumps(done))
    c.flush()
    return done | {"tries": tries}


def _recent_authors(t: Target, channel_ids: list[str]) -> dict[str, list[str]]:
    ids = ",".join(f"('{x}'::uuid)" for x in channel_ids)
    out: dict[str, list[str]] = {}
    for ch, user in t.query(
        f"select c.id, a.u from (values {ids}) c(id) join community.channels h on h.id = c.id, lateral (select distinct author_user_id as u from "
        "(select author_user_id from messaging.messages m where m.channel_id = c.id and m.status='ACTIVE' "
        "order by channel_seq desc limit 40) x) a "
        "where exists (select 1 from community.community_memberships cm where cm.community_id = h.community_id "
        "and cm.user_id = a.u and cm.status = 'ACTIVE' and cm.joined_at is not null and cm.left_at is null)"
    ):
        out.setdefault(ch, []).append(user)
    return out


def _report_sql(reports: list[tuple[str, str, str, str, str, str]], at: str) -> bytes:
    """(id, community, channel, message, reporter, reason): most are still open, some were acted on."""
    vals = ",".join("(" + ",".join(f"'{x}'" for x in row) + ")" for row in reports)
    return (
        "INSERT INTO messaging.message_reports (id, community_id, channel_id, message_id, reporter_id, reason, state, resolved_by, resolved_at, created_at, updated_at) "
        "SELECT v.id::uuid, v.com::uuid, v.ch::uuid, v.msg::uuid, v.rep::uuid, v.reason, CASE WHEN v.acted THEN 'ACTIONED' ELSE 'OPEN' END, "
        f"CASE WHEN v.acted THEN c.owner_user_id END, CASE WHEN v.acted THEN '{at}'::timestamptz END, '{at}', '{at}' "
        f"FROM (SELECT *, abs(hashtext(msg)) % 10 < 4 AS acted FROM (VALUES {vals}) q(id, com, ch, msg, rep, reason)) v "
        "JOIN community.communities c ON c.id = v.com::uuid ON CONFLICT DO NOTHING;\n"
    ).encode()


def abuse(t: Target, root: Path, log: Log, *, offset: int, false_reports: int, salt: str) -> dict[str, int]:
    """Places the samples not placed yet (`offset` counts raw rows already used)."""
    r = rng(SEED, salt, offset)
    raw = train_write.read_raw(root / "train" / "raw", "moderation")
    rows = [x for x in raw[offset:] if x["label"] == x["judge"] and x["label"] in REASON]
    by_lang: dict[str, list[dict[str, Any]]] = {}
    for ch in live._channels(t, root):
        by_lang.setdefault(ch["lang"], []).append(ch)
    placed = reports = 0
    r.shuffle(rows)
    with open(root / "train" / "raw" / "abuse_placed.jsonl", "a", encoding="utf8") as f:
        for lang in ("vi", "en"):
            todo = [x for x in rows if x["lang"] == lang]
            for k in range(0, len(todo), 200):
                batch = todo[k : k + 200]
                spots = r.sample(by_lang[lang], min(len(batch) * 2, len(by_lang[lang])))
                authors = _recent_authors(t, [x["id"] for x in spots])
                spots = [x for x in spots if len(authors.get(x["id"], [])) >= 3]
                sql: list[bytes] = []
                reps: list[tuple[str, str, str, str, str, str]] = []
                now = datetime.now(UTC)
                for item, ch in zip(batch, spots, strict=False):
                    cast = authors[ch["id"]]
                    r.shuffle(cast)
                    mid = new_id(now, r)
                    msg = (mid, cast[0], new_id(now, r), item["text"], iso(now))
                    sql.append(live.write_sql(ch["id"], ch["community_id"], [msg]).encode())
                    for who in cast[1 : 2 + r.choice([0, 0, 1, 2])]:
                        reps.append((new_id(now, r), ch["community_id"], ch["id"], mid, who, REASON[item["label"]]))
                    f.write(json.dumps({"message_id": mid, "label": item["label"], "lang": lang}) + "\n")
                    placed += 1
                if reps:
                    sql.append(_report_sql(reps, iso(now)))
                    t.script(iter(sql))
                    f.flush()
                    reports += len(reps)
    if false_reports:
        t.script(_false_reports(false_reports))
    log(f"abuse: {placed} messages, {reports} reports, up to {false_reports} mistaken reports")
    return {"offset": len(raw), "messages": placed, "reports": reports, "false_reports": false_reports}


def _false_reports(n: int) -> Iterator[bytes]:
    """Ordinary messages somebody reported anyway; moderators dismissed most of them."""
    yield (
        "INSERT INTO messaging.message_reports (id, community_id, channel_id, message_id, reporter_id, reason, state, resolved_by, resolved_at, created_at, updated_at) "
        "SELECT gen_random_uuid(), q.community_id, q.channel_id, q.id, q.reporter, q.reason, q.st, CASE WHEN q.st <> 'OPEN' THEN q.owner END, "
        "CASE WHEN q.st <> 'OPEN' THEN q.at + interval '5 hours' * random() END, q.at, q.at FROM ("
        "SELECT m.id, m.community_id, m.channel_id, c.owner_user_id AS owner, m.created_at + interval '30 minutes' * random() AS at, "
        # From the id, not random(): the planner shares one random() with ORDER BY, and every row would get the same.
        "(ARRAY['OTHER','MISINFORMATION','HARASSMENT','SPAM','SPAM'])[1 + abs(hashtext(m.id::text)) % 5] AS reason, "
        "(ARRAY['DISMISSED','DISMISSED','DISMISSED','OPEN'])[1 + abs(hashtext('s' || m.id::text)) % 4] AS st, "
        "(SELECT x.author_user_id FROM messaging.messages x WHERE x.channel_id = m.channel_id AND x.channel_seq > m.channel_seq "
        "AND x.author_user_id <> m.author_user_id ORDER BY x.channel_seq LIMIT 1) AS reporter "
        "FROM messaging.messages m TABLESAMPLE SYSTEM (1) JOIN community.communities c ON c.id = m.community_id "
        "WHERE m.status = 'ACTIVE' AND m.body_text IS NOT NULL AND m.created_at < now() - interval '1 day' "
        f"ORDER BY random() LIMIT {int(n)}) q WHERE q.reporter IS NOT NULL ON CONFLICT DO NOTHING;\n"
    ).encode()
