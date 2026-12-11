# ruff: noqa: E501 - SQL text reads better unwrapped
"""Rows for the newer contexts, next to a loaded world: social graph, money,
cosmetics, voice history (SQL in `sql/`), DMs and TEXT Glints (composed here).

Each step runs once; `extras.json` in the output root remembers what ran.
Local allowlisted containers only (see `load.Target`)."""

from __future__ import annotations

import json
import random
import uuid
from collections.abc import Callable, Iterator
from dataclasses import dataclass
from datetime import UTC, datetime, timedelta
from pathlib import Path
from typing import Any

from . import composer
from .core import PACK_ROOT, iso, rng
from .load import Target, _esc
from .shards import read_rows

Log = Callable[[str], None]
SQL_STEPS = {"social": "01_social.sql", "money": "02_money.sql", "world": "03_world.sql", "counters": "09_counters.sql"}
STEPS = ["social", "money", "world", "dms", "glints", "abuse", "counters"]
# psql variables per round. Round 2 ran after X4..X9 joined: more edges per person, because 2 follows each is too
# sparse for a recommender, and fewer new wallets, because the people of round 1 are asked again.
RATES: dict[int, dict[str, float]] = {
    1: {
        "seed": 0.2611,
        "friend_p": 0.5,
        "closure_p": 0.0,
        "owner_p": 0.22,
        "peer_p": 0.22,
        "wallet_p": 0.30,
        "host_p": 0.03,
    },
    2: {
        "seed": 0.5177,
        "friend_p": 0.25,
        "closure_p": 0.035,
        "owner_p": 0.30,
        "peer_p": 0.42,
        "wallet_p": 0.22,
        "host_p": 0.015,
    },
}
DM_SHARE = {1: 0.6, 2: 0.26}
NEW_GLINTS = 187_000
SEED = 20261215
REACTIONS = ["like", "like", "like", "fire", "fire", "laugh", "wow", "clap", "sad"]


def new_id(ts: datetime, r: random.Random) -> str:
    v = (int(ts.timestamp() * 1000) << 80) | (7 << 76) | (r.getrandbits(12) << 64) | (2 << 62) | r.getrandbits(62)
    return str(uuid.UUID(int=v))


@dataclass(frozen=True)
class Person:
    id: str
    name: str
    lang: str
    interests: tuple[str, ...]
    age_band: str
    gender: str
    occupation: str
    voice: dict[str, str]
    created_at: str

    def speaker(self, letter: str) -> dict[str, Any]:
        return {
            "letter": letter,
            "name": self.name,
            "age_band": self.age_band,
            "gender": self.gender,
            "occupation": self.occupation,
            "voice": self.voice,
            "write_lang": self.lang,
        }


def people(root: Path) -> dict[str, Person]:
    """Personas of every loaded world, by user id (only vi/en writers: the composer speaks those)."""
    out: dict[str, Person] = {}
    voices: dict[tuple[tuple[str, str], ...], dict[str, str]] = {}
    for d in sorted(root.iterdir()):
        if d.name == "S" or not (d / "operational").is_dir() or not (d / "world").is_dir():
            continue  # S was unloaded: its people are not in the database
        for u in read_rows(d / "world", "users"):
            if u["status"] != "ACTIVE" or u["write_lang"] not in ("vi", "en"):
                continue
            voice = voices.setdefault(tuple(sorted(u["voice"].items())), u["voice"])
            out[u["id"]] = Person(
                u["id"],
                (u["first_name"] or u["display_name"])[:30],
                u["write_lang"],
                tuple(u["interests"]),
                u["age_band"],
                u["gender"],
                u["occupation"],
                voice,
                u["created_at"],
            )
    return out


class Copy:
    """Rows buffered per table and flushed as one transaction, parents first."""

    def __init__(self, t: Target, order: list[tuple[str, list[str]]]) -> None:
        self.t = t
        self.order = order
        self.rows: dict[str, list[str]] = {name: [] for name, _ in order}
        self.total = 0

    def add(self, table: str, *vals: Any) -> None:
        cells = ["\\N" if v is None else "t" if v is True else "f" if v is False else _esc(str(v)) for v in vals]
        self.rows[table].append("\t".join(cells))

    def flush(self) -> None:
        def body() -> Iterator[bytes]:
            yield b"SET synchronous_commit = off;\nBEGIN;\n"
            for name, cols in self.order:
                if self.rows[name]:
                    yield f"COPY {name} ({','.join(cols)}) FROM STDIN;\n".encode()
                    yield ("\n".join(self.rows[name]) + "\n\\.\n").encode()
            yield b"COMMIT;\n"

        self.t.script(body())
        self.total += sum(map(len, self.rows.values()))
        for v in self.rows.values():
            v.clear()


def _dms(t: Target, root: Path, log: Log, rnd: int = 1) -> dict[str, int]:
    who = people(root)
    cols = "id channel_id direct_conversation_id channel_seq author_user_id client_message_id body_text created_at updated_at"
    c = Copy(
        t,
        [
            (
                "messaging.direct_conversations",
                [
                    "id",
                    "user_low_id",
                    "user_high_id",
                    "created_by_user_id",
                    "last_message_id",
                    "last_message_at",
                    "created_at",
                    "updated_at",
                ],
            ),
            (
                "messaging.channel_sequences",
                ["id", "channel_id", "last_seq", "updated_at_source", "created_at", "updated_at"],
            ),
            ("messaging.messages", cols.split()),
        ],
    )
    pairs = t.query(
        "select user_low_id, user_high_id, extract(epoch from accepted_at) from identity.friendships f where status='ACCEPTED' "
        "and not exists (select 1 from messaging.direct_conversations d where d.user_low_id=f.user_low_id and d.user_high_id=f.user_high_id) "
        "order by f.id"
    )
    r = rng(SEED, "dms") if rnd == 1 else rng(SEED, "dms", rnd)
    share = DM_SHARE[rnd]
    now = datetime.now(UTC) - timedelta(minutes=5)
    n = chats = 0
    for lo, hi, acc in pairs:
        a, b = who.get(lo), who.get(hi)
        if a is None or b is None or a.lang != b.lang or r.random() > share:
            continue
        start = max(datetime.fromtimestamp(float(acc), UTC), now - timedelta(days=365))
        if start >= now:
            continue
        conv = new_id(start, r)
        common = [x for x in a.interests if x in b.interests] or list(a.interests) or ["lifestyle.daily"]
        stamps = sorted(start + (now - start) * r.random() for _ in range(1 + int(r.random() ** 2 * 5)))
        seq = 0
        at = start
        rows: list[tuple[Any, ...]] = []
        for s in stamps:
            at = max(at + timedelta(seconds=30), s)
            for turn in composer.compose(
                r,
                n=r.randint(3, 14),
                lang=a.lang,
                topic=r.choice(common),
                intent=r.choice(["casual_life", "casual_life", "sharing", "qa", "planning", "short"]),
                speakers=[a.speaker("a"), b.speaker("b")],
            ):
                at += timedelta(seconds=4 + r.expovariate(1 / 25))
                if at >= now or turn["spam"]:
                    break
                seq += 1
                rows.append(
                    (
                        new_id(at, r),
                        conv,
                        conv,
                        seq,
                        lo if turn["s"] == "a" else hi,
                        new_id(at, r),
                        turn["t"],
                        iso(at),
                        iso(at),
                    )
                )
        if not rows:
            continue
        c.add(
            "messaging.direct_conversations",
            conv,
            lo,
            hi,
            rows[0][4],
            rows[-1][0],
            rows[-1][7],
            iso(start),
            rows[-1][7],
        )
        c.add("messaging.channel_sequences", new_id(start, r), conv, seq, rows[-1][7], iso(start), rows[-1][7])
        for x in rows:
            c.add("messaging.messages", *x)
        n += seq
        chats += 1
        if len(c.rows["messaging.messages"]) > 100_000:
            c.flush()
            log(f"{chats} direct conversations, {n} messages")
    c.flush()
    return {"direct_conversations": chats, "messages": n}


def _glints(t: Target, root: Path, log: Log) -> dict[str, int]:
    who = people(root)
    ids = sorted(who)
    r = rng(SEED, "glints")
    by_topic: dict[str, list[str]] = {}
    for p in who.values():
        for topic in p.interests:
            by_topic.setdefault(topic, []).append(p.id)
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
    seen: set[str] = set()
    done: dict[str, int] = dict.fromkeys(("glints", "comments", "reactions", "bookmarks"), 0)
    for i in range(80_000):
        a = who[r.choice(ids)]
        topic = r.choice(a.interests) if a.interests else "lifestyle.daily"
        crowd = by_topic.get(topic, ids)
        near = [x for x in (who[y] for y in r.sample(crowd, min(8, len(crowd)))) if x.lang == a.lang and x.id != a.id][
            :5
        ]
        cast = {"a": a} | dict(zip("bcdef", near, strict=False))
        turns = composer.compose(
            r,
            n=r.randint(1, 7),
            lang=a.lang,
            topic=topic,
            intent=r.choice(["sharing", "sharing", "discussion", "qa", "casual_life"]),
            speakers=[p.speaker(k) for k, p in cast.items()],
        )
        if not turns or turns[0]["spam"] or len(turns[0]["t"]) < 25 or turns[0]["t"] in seen:
            continue
        first = turns[0]
        seen.add(first["t"])
        author = cast[first["s"]]
        born = max(datetime.fromisoformat(author.created_at.replace("Z", "+00:00")), now - timedelta(days=240))
        if born >= now:
            continue
        at = born + (now - born) * r.random() ** 0.6
        gid = new_id(at, r)
        comments = []
        ct = at
        for turn in turns[1:]:
            ct += timedelta(seconds=40 + r.expovariate(1 / 1500))
            if ct < now and not turn["spam"]:
                comments.append((new_id(ct, r), gid, cast[turn["s"]].id, turn["t"], iso(ct), iso(ct)))
        fans = (
            r.sample(ids, min(len(ids), int(r.paretovariate(1.1) * 3) if r.random() < 0.9 else 0, 300)) if ids else []
        )
        public = r.random() < 0.82
        c.add(
            "publishing.glints", gid, author.id, "PERSONAL", "TEXT", first["t"],
            "PUBLIC" if public else r.choice(["FOLLOWERS", "FRIENDS"]), public, "PUBLISHED", iso(at),
            len(fans), len(comments), True, iso(at), iso(at),
        )  # fmt: skip
        c.add("publishing.glint_topics", gid, topic.rsplit(".", 1)[-1])
        for x in comments:
            c.add("publishing.glint_comments", *x)
        for u in fans:
            rt = iso(at + (now - at) * min(0.99, r.expovariate(8)))
            c.add("publishing.glint_reactions", gid, u, r.choice(REACTIONS), rt)
            if r.random() < 0.08:
                c.add("publishing.glint_bookmarks", u, gid, rt)
                done["bookmarks"] += 1
        done["glints"] += 1
        done["comments"] += len(comments)
        done["reactions"] += len(fans)
        if i % 10_000 == 9_999:
            c.flush()
            log(json.dumps(done))
    c.flush()
    return done


def run(t: Target, root: Path, steps: list[str], log: Log, *, again: bool = False, turn: int = 1) -> dict[str, Any]:
    state_file = root / "extras.json"
    state: dict[str, Any] = json.loads(state_file.read_text(encoding="utf8")) if state_file.exists() else {}
    sets = "".join(f"\\set {k} {v}\n" for k, v in RATES[turn].items()).encode()
    prelude = sets + (PACK_ROOT / "sql" / "00_prelude.sql").read_bytes()
    for step in steps:
        name = step if turn == 1 else f"{step}#{turn}"
        if name in state and step not in ("counters", "abuse") and not again:
            log(f"{name}: already done {state[name].get('at')}")
            continue
        log(f"{step}: started")
        res: dict[str, Any] = {}
        if step in SQL_STEPS:
            t.script(iter([prelude, (PACK_ROOT / "sql" / SQL_STEPS[step]).read_bytes()]))
        elif step == "dms":
            res = dict(_dms(t, root, log, turn))
        elif step == "glints":
            from . import taste

            res = taste.glints(t, root, log, target=NEW_GLINTS, salt=name) if turn > 1 else _glints(t, root, log)
        else:
            from . import taste

            before = int(state.get(name, {}).get("offset", 0))
            res = taste.abuse(t, root, log, offset=before, false_reports=0 if before else 8_000, salt=name)
        state[name] = {"at": datetime.now().isoformat(timespec="seconds"), **res}
        state_file.write_text(json.dumps(state, indent=2), encoding="utf8")
        log(f"{step}: done {json.dumps(res)}")
    return state
