# ruff: noqa: E501 - SQL text reads better unwrapped
"""Keeps adding new conversations to a loaded database, until told to stop.

Each cycle writes one conversation by the local Ollama model (free) and a few
by the composer, in public-to-the-speakers channels: the speakers are people
who wrote in that channel recently and are still active members. Message time
is now, sequence numbers come from the same row Messaging locks, and no outbox
event is written (nothing is pushed or notified).

Stops on the stop file (`<out>/live/STOP`), or when the disk gets low.
"""

from __future__ import annotations

import asyncio
import ctypes
import json
import random
import shutil
import sys
import time
from datetime import UTC, datetime, timedelta
from pathlib import Path
from typing import Any
from zoneinfo import ZoneInfo

import httpx

from . import composer, generate, prompts, quality
from .core import iso
from .extras import Person, new_id, people
from .load import Target
from .shards import read_rows

MIN_FREE_GB = 15


def _lit(s: str | None) -> str:
    return "NULL" if s is None else "'" + s.replace("'", "''") + "'"


def _speakers(t: Target, channel_id: str, community_id: str, who: dict[str, Person], r: random.Random) -> list[Person]:
    rows = t.query(
        "select distinct x.author_user_id from (select author_user_id from messaging.messages "
        f"where channel_id='{channel_id}' and status='ACTIVE' order by channel_seq desc limit 60) x "
        "join community.community_memberships m on m.user_id = x.author_user_id and m.status='ACTIVE' "
        f"and m.community_id='{community_id}'"
    )
    pool = [who[x[0]] for x in rows if x[0] in who]
    return r.sample(pool, min(len(pool), r.choice([2, 2, 3, 3, 4])))


def write_sql(channel_id: str, community_id: str, rows: list[tuple[str, str, str, str, str]]) -> str:
    """One transaction: lock the sequence, append (id, author, client id, body, time), advance the counters.

    `rows` times are shifted by the caller; here they are only kept after the
    channel's newest message so time and sequence stay in the same order."""
    vals = ",".join(
        f"({i},'{a}'::uuid,'{b}'::uuid,'{c}'::uuid,{_lit(d)},'{e}'::timestamptz)"
        for i, (a, b, c, d, e) in enumerate(rows, 1)
    )
    n = len(rows)
    return (
        "BEGIN;\n"
        f"SELECT last_seq FROM messaging.channel_sequences WHERE channel_id='{channel_id}' FOR UPDATE;\n"
        "INSERT INTO messaging.messages (id, community_id, channel_id, channel_seq, author_user_id, client_message_id, body_text, created_at, updated_at)\n"
        f"SELECT v.id, '{community_id}', '{channel_id}', s.last_seq + v.n, v.author, v.cid, v.body, v.at, v.at\n"
        f"FROM (VALUES {vals}) v(n, id, author, cid, body, at), messaging.channel_sequences s WHERE s.channel_id='{channel_id}';\n"
        f"UPDATE messaging.channel_sequences SET last_seq = last_seq + {n}, updated_at = now(), version = version + 1 WHERE channel_id='{channel_id}';\n"
        f"UPDATE community.channels SET message_count = message_count + {n}, last_message_id = '{rows[-1][0]}' WHERE id='{channel_id}';\n"
        "COMMIT;\n"
    )


def _insert(
    t: Target, ch: dict[str, Any], cast: dict[str, Person], turns: list[tuple[str, str]], r: random.Random
) -> list[str]:
    now = datetime.now(UTC)
    last = t.query(
        f"select extract(epoch from created_at) from messaging.messages where channel_id='{ch['id']}' order by channel_seq desc limit 1"
    )
    gaps = [3 + r.expovariate(1 / 14) for _ in turns]
    start = now - timedelta(seconds=sum(gaps))
    if last:
        start = max(start, datetime.fromtimestamp(float(last[0][0]), UTC) + timedelta(milliseconds=5))
    scale = max(0.001, min(1.0, (now - start).total_seconds() / sum(gaps)))
    rows = []
    at = start
    for (letter, text), gap in zip(turns, gaps, strict=True):
        at += timedelta(seconds=gap * scale)
        mid = new_id(at, r)
        rows.append((mid, cast[letter].id, new_id(at, r), text, iso(at)))
    t.script(iter([write_sql(ch["id"], ch["community_id"], rows).encode()]))
    return [x[0] for x in rows]


def _llm(
    model: str, ch: dict[str, Any], cast: dict[str, Person], n: int, intent: str, r: random.Random
) -> list[tuple[str, str]]:
    plan = {"lang": ch["lang"], "intent": intent, "n_turns": n, "topic_seed": ch["topic"], "tags": []}
    ctx = {
        "community_name": ch["community"],
        "community_desc": ch["desc"],
        "channel_name": ch["name"],
        "local_time": datetime.now(ZoneInfo(ch["tz"])).strftime("%A %d/%m/%Y %H:%M"),
        "speakers": [p.speaker(k) for k, p in cast.items()],
        "fact": None,
    }
    system, user = prompts.build(plan, ctx, r, n=n)

    async def call() -> str:
        async with httpx.AsyncClient() as client:
            return (await generate._call(client, model, system, user, n, r.getrandbits(31), 0.95))[0]

    v = quality.check(asyncio.run(call()), list(cast), n, ch["lang"], None)
    return [(x.speaker, x.text) for x in v.turns] if v.ok else []


def _channels(t: Target, root: Path) -> list[dict[str, Any]]:
    comm: dict[str, dict[str, Any]] = {}
    for d in sorted(root.iterdir()):
        if (d / "operational").is_dir() and (d / "world").is_dir():
            for c in read_rows(d / "world", "communities"):
                if c["state"] == "ACTIVE" and c["lang"] in ("vi", "en"):
                    comm[c["id"]] = {
                        "lang": c["lang"], "topic": c["topic"], "community": c["name"],
                        "desc": c["description"][:240], "tz": c["tz"],
                    }  # fmt: skip
    rows = t.query(
        "select c.id, c.community_id, c.name from community.channels c "
        "join messaging.channel_sequences s on s.channel_id = c.id and s.last_seq > 10 "
        "where c.channel_type='TEXT' and c.state='ACTIVE' order by c.id"
    )
    return [{"id": a, "community_id": b, "name": n, **comm[b]} for a, b, n in rows if b in comm]


def run(
    t: Target, root: Path, *, model: str, burst: int, pause: float, max_cycles: int | None = None, llm_every: int = 1
) -> None:
    generate.assert_free_local(generate.OLLAMA)
    home = root / "live"
    home.mkdir(parents=True, exist_ok=True)
    stop = home / "STOP"
    stop.unlink(missing_ok=True)

    def log(msg: str) -> None:
        with open(home / "live.log", "a", encoding="utf8") as f:
            f.write(f"{time.strftime('%Y-%m-%d %H:%M:%S')} {msg}\n")

    if sys.platform == "win32":  # below-normal priority: never compete with the owner's own work
        ctypes.windll.kernel32.SetPriorityClass(ctypes.windll.kernel32.GetCurrentProcess(), 0x4000)
    who, channels = people(root), _channels(t, root)
    log(f"started: {len(who)} people, {len(channels)} channels, model {model}")
    r = random.Random()
    total = {"llm": 0, "composer": 0, "llm_rejected": 0, "cycles": 0}
    intents = ["casual_life", "casual_life", "discussion", "sharing", "qa", "planning", "short"]
    while not stop.exists() and (max_cycles is None or total["cycles"] < max_cycles):
        if shutil.disk_usage("C:/" if sys.platform == "win32" else "/").free < MIN_FREE_GB * 1e9:
            log(f"stopped: less than {MIN_FREE_GB} GB free on the system disk")
            return
        try:
            use_llm = llm_every > 0 and total["cycles"] % llm_every == 0
            for k in range(0 if use_llm else 1, 1 + burst):
                ch = r.choice(channels)
                found = _speakers(t, ch["id"], ch["community_id"], who, r)
                if len(found) < 2:
                    continue
                cast = dict(zip("abcdef", found, strict=False))
                intent = r.choice(intents)
                labels: list[dict[str, Any]] = []
                if k == 0:
                    turns = _llm(model, ch, cast, r.randint(4, 12), intent, r)
                    source = "llm"
                    if not turns:
                        total["llm_rejected"] += 1
                else:
                    composed = composer.compose(
                        r, n=r.randint(3, 16), lang=ch["lang"], topic=ch["topic"], intent=intent,
                        speakers=[p.speaker(x) for x, p in cast.items()],
                    )  # fmt: skip
                    turns = [(x["s"], x["t"]) for x in composed]
                    labels = [{f: x[f] for f in ("arc", "intent", "sentiment", "spam", "lang")} for x in composed]
                    source = "composer"
                if turns:
                    ids = _insert(t, ch, cast, turns, r)
                    total[source] += len(ids)
                    with open(home / f"labels-{time.strftime('%Y%m%d')}.jsonl", "a", encoding="utf8") as f:
                        f.write(
                            json.dumps(
                                {
                                    "channel_id": ch["id"],
                                    "at": time.time(),
                                    "n": len(ids),
                                    "intent": intent,
                                    "source": source,
                                    "topic": ch["topic"],
                                    "ids": ids,
                                    "labels": labels,
                                }
                            )
                            + "\n"
                        )
        except (httpx.HTTPError, generate.OllamaDown, RuntimeError, OSError) as e:
            log(f"{type(e).__name__}: {str(e)[:160]}; waiting 60 s")
            time.sleep(60)
        total["cycles"] += 1
        if total["cycles"] % 20 == 1:
            log(json.dumps(total))
        time.sleep(pause)
    log("stopped " + json.dumps(total))
