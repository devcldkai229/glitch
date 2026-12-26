# ruff: noqa: E501 - SQL text and question forms read better unwrapped
"""Training datasets from the worlds, the local database and the model-written rows.

`<out>/train/datasets/<name>/{train,val,test}-*.jsonl.zst` plus DATASET_CARD.md
and manifest.json. Splits never share a community (text, questions), a writing
batch (moderation), a channel (model-written) or a period (recommendation).
Offline: local files and the allowlisted local container, read-only.
"""

from __future__ import annotations

import bisect
import hashlib
import json
import math
import random
import subprocess
import time
from collections import Counter, defaultdict
from collections.abc import Callable, Iterable, Iterator
from pathlib import Path
from typing import Any

from . import golden, train_rec, train_write
from .load import Target
from .shards import ShardWriter, read_rows
from .train_write import key

Log = Callable[[str], None]
SPLITS = ("train", "val", "test")
SEED = 20261211
FEED = 13  # impressions per simulated feed visit
VISITS = 1_200_000

ASK: dict[str, dict[str, list[str]]] = {
    "price": {
        "vi": [
            "Phí {t} là bao nhiêu?",
            "{t} hết bao nhiêu tiền vậy mn?",
            "cho hỏi giá {t} với",
            "{t} đóng bao nhiêu ta?",
            "Chi phí cho {t} hiện giờ là mấy?",
        ],
        "en": [
            "How much is the {t}?",
            "what's the price of {t}?",
            "cost of {t}?",
            "how much do we pay for {t}?",
            "What does {t} cost now?",
        ],
    },
    "meeting": {
        "vi": [
            "{t} họp vào lúc nào?",
            "mấy giờ {t} vậy?",
            "lịch {t} là khi nào mn ơi",
            "Khi nào thì {t}?",
            "{t} hẹn hôm nào ta?",
        ],
        "en": [
            "When is the {t} meeting?",
            "what time is {t}?",
            "when do we meet for {t}?",
            "{t} schedule?",
            "What day is {t}?",
        ],
    },
    "deadline": {
        "vi": [
            "Hạn chót của {t} là khi nào?",
            "{t} deadline hôm nào vậy?",
            "tới ngày nào phải xong {t}?",
            "bao giờ hết hạn {t}?",
            "Chốt hạn {t} ngày mấy?",
        ],
        "en": [
            "When is the {t} deadline?",
            "when is {t} due?",
            "last day for {t}?",
            "by when do we need {t}?",
            "What's the due date of {t}?",
        ],
    },
    "decision": {
        "vi": [
            "Nhóm đã chốt gì về {t}?",
            "{t} quyết sao rồi mn?",
            "cuối cùng {t} tính thế nào?",
            "kết luận về {t} là gì?",
            "Vụ {t} chốt phương án nào?",
        ],
        "en": [
            "What was decided about {t}?",
            "what did we settle on for {t}?",
            "final call on {t}?",
            "{t}: what's the plan?",
            "Which option won for {t}?",
        ],
    },
}


def worlds(root: Path, *, people: bool = True) -> list[str]:
    """Loaded worlds: the ones with people of their own, or every one with labelled messages. S was unloaded."""
    part = "world" if people else "operational/labels"
    return [
        d.name for d in sorted(root.iterdir()) if d.name != "S" and (d / "operational").is_dir() and (d / part).is_dir()
    ]


def split_of(group: str) -> str:
    """80/10/10, stable across runs: the same community is always in the same split."""
    x = hashlib.blake2b(f"{SEED}:{group}".encode(), digest_size=4).digest()[0]
    return "train" if x < 205 else "val" if x < 230 else "test"


def write_side(d: Path, name: str, rows: Iterable[dict[str, Any]]) -> int:
    with ShardWriter(d, name, 200_000) as w:
        for row in rows:
            w.write(row)
    return w.count


class Sets:
    """One dataset: a shard writer per split, and the counts for the card."""

    def __init__(self, home: Path, name: str) -> None:
        d = home / name
        for old in d.glob("*.jsonl.zst"):
            old.unlink()
        self.w = {s: ShardWriter(d, s, 200_000) for s in SPLITS}
        self.stats: dict[str, Counter[str]] = defaultdict(Counter)

    def add(self, split: str, row: dict[str, Any], *count: str) -> None:
        self.w[split].write(row)
        for c in count:
            self.stats[c][str(row.get(c))] += 1

    def close(self) -> dict[str, Any]:
        rows = {s: int(w.close()["rows"]) for s, w in self.w.items()}
        by = {k: dict(v.most_common(60)) for k, v in self.stats.items()}
        return {"rows": rows, "total": sum(rows.values()), "by": by}


def joined(world: Path) -> Iterator[tuple[dict[str, Any], dict[str, Any]]]:
    """(label, message) pairs. Both files are written in about the same order, so little is held back."""
    msgs = read_rows(world / "operational" / "messaging", "messages")
    ahead: dict[str, dict[str, Any]] = {}
    for lab in read_rows(world / "operational" / "labels", "messages"):
        mid = lab["message_id"]
        m = ahead.pop(mid, None)
        while m is None:
            nxt = next(msgs, None)
            if nxt is None:
                break
            if nxt["id"] == mid:
                m = nxt
            else:
                ahead[nxt["id"]] = nxt
        if m is not None:
            yield lab, m


def text_labels(root: Path, home: Path, log: Log) -> dict[str, Any]:
    """Every distinct composer message once, with its labels."""
    out = Sets(home, "text_labels")
    seen: set[int] = set()
    read = 0
    for name in worlds(root, people=False):
        for lab, m in joined(root / name):
            read += 1
            body = m.get("body_text")
            if not body or len(body) < 2:
                continue
            h = int.from_bytes(hashlib.blake2b(key(body).encode(), digest_size=8).digest())
            if h in seen:
                continue
            seen.add(h)
            fields = {f: lab[f] for f in ("intent", "sentiment", "topic", "arc", "spam", "lang", "source")}
            row = {"id": lab["message_id"], "text": body, **fields}
            out.add(split_of(m["community_id"]), row, "intent", "sentiment", "lang", "spam", "topic")
        log(f"text_labels {name}: read {read}, kept {len(seen)}")
    res = out.close()
    res["read"] = read
    return res


def moderation(home: Path, raw: Path, log: Log) -> dict[str, Any]:
    """Model-written samples both passes agree on, composer spam, and ordinary chat as negatives."""
    out = Sets(home, "moderation")
    disputed = Sets(home, "moderation_disputed")  # writer and judge differ: the first thing to review by hand
    seen: set[str] = set()
    for row in train_write.read_raw(raw, "moderation"):
        seen.add(key(row["text"]))
        target = out if row["label"] == row["judge"] else disputed
        target.add(split_of(row["batch"]), {**row, "origin": "llm"}, "label", "lang", "origin")
    for row in train_write.read_raw(raw, "teacher"):
        k = key(row["text"])
        if row["safety"] == "ok" and k and k not in seen:
            seen.add(k)
            base = {f: row[f] for f in ("text", "lang", "topic")}
            r = {**base, "label": "ok", "judge": "ok", "origin": "chat"}
            out.add(split_of(row["window"].split(":")[0]), r, "label", "lang", "origin")
    for split in SPLITS:
        for row in read_rows(home / "text_labels", split):
            if row["spam"] and (k := key(row["text"])) not in seen:
                seen.add(k)
                base = {f: row[f] for f in ("text", "lang", "topic")}
                r = {**base, "label": "spam", "judge": None, "origin": "composer"}
                out.add(split, r, "label", "lang", "origin")
    log("moderation written")
    res = out.close()
    res["disputed"] = disputed.close()["total"]
    return res


def llm_rows(home: Path, raw: Path, kind: str, name: str, *count: str) -> dict[str, Any]:
    out = Sets(home, name)
    for row in train_write.read_raw(raw, kind):
        out.add(split_of(row["window"].split(":")[0]), row, *count)
    return out.close()


def retrieval(root: Path, home: Path, log: Log) -> dict[str, Any]:
    """Questions over planted facts: the messages that answer, outdated answers, same-channel negatives."""
    out = Sets(home, "retrieval_qa")
    r = random.Random(SEED)
    for name in worlds(root):
        d = root / name
        facts = list(read_rows(d / "world", "facts"))
        if not facts:
            continue
        comm = {int(c["idx"]): c["id"] for c in read_rows(d / "world", "communities")}
        kw: dict[str, set[str]] = defaultdict(set)
        for f in facts:
            if f["keyword"]:
                kw[f["channel_id"]].add(f["keyword"].casefold())
        hits: dict[tuple[str, str], list[tuple[str, str]]] = defaultdict(list)
        others: dict[str, list[tuple[str, str]]] = defaultdict(list)
        for m in read_rows(d / "operational" / "messaging", "messages"):
            body = m.get("body_text")
            if not body or m["channel_id"] not in kw:
                continue
            low = body.casefold()
            found = [k for k in kw[m["channel_id"]] if k in low]
            for k in found:
                hits[(m["channel_id"], k)].append((m["id"], body))
            if not found and len(body) > 15:
                pool = others[m["channel_id"]]
                if len(pool) < 40:
                    pool.append((m["id"], body))
                elif r.random() < 0.05:
                    pool[r.randrange(40)] = (m["id"], body)
        split = {f["id"]: golden.split_statement(f["statement"]) for f in facts}
        for g in golden.build(facts, comm, {}):
            topic, statement = split[g["id"]]
            found_msgs = hits.get((g["channel_id"], (g["keyword"] or "").casefold()), [])
            # Best evidence first: the planted sentence itself, then anything that repeats its key value.
            found_msgs.sort(key=lambda x: statement.casefold() not in x[1].casefold())
            lang = g["lang"] if g["lang"] in ("vi", "en") else "en"
            neg = others.get(g["channel_id"], [])
            row = {
                **{f: g[f] for f in ("community_id", "channel_id", "kind", "answer", "keyword", "stale_answers")},
                "fact_id": g["id"],
                "as_of": g["as_of"],
                "lang": lang,
                "answerable": bool(found_msgs),
                "positives": [{"id": i, "text": b} for i, b in found_msgs[:3]],
            }
            for q in ASK.get(g["kind"], ASK["decision"])[lang]:
                bad = [{"id": i, "text": b} for i, b in r.sample(neg, min(8, len(neg)))]
                full = {**row, "question": q.format(t=topic), "negatives": bad}
                out.add(split_of(str(g["community_id"])), full, "kind", "lang", "answerable")
        log(f"retrieval_qa {name}: {len(facts)} facts")
    return out.close()


def stream(t: Target, sql: str) -> Iterator[list[str]]:
    cmd = t._cmd("-c", f"COPY ({sql}) TO STDOUT")
    p = subprocess.Popen(cmd, stdout=subprocess.PIPE, stderr=subprocess.PIPE)
    if p.stdout is None or p.stderr is None:
        raise RuntimeError("psql output is not available")
    for line in p.stdout:
        yield line.decode("utf8").rstrip("\r\n").split("\t")
    err = p.stderr.read()
    if p.wait():
        raise RuntimeError(err.decode("utf8", "replace")[:500])


EVENTS = {  # event → (what the item is, user, item, time, from)
    "join": (
        "community",
        "user_id",
        "community_id",
        "joined_at",
        "community.community_memberships where status='ACTIVE' and joined_at is not null",
    ),
    "follow": ("user", "follower_id", "followee_id", "created_at", "identity.user_follows"),
    "friend": ("user", "user_low_id", "user_high_id", "accepted_at", "identity.friendships where status='ACCEPTED'"),
    "glint_react": ("glint", "user_id", "glint_id", "created_at", "publishing.glint_reactions"),
    "glint_bookmark": ("glint", "user_id", "glint_id", "created_at", "publishing.glint_bookmarks"),
    "glint_comment": (
        "glint",
        "author_user_id",
        "glint_id",
        "created_at",
        "publishing.glint_comments where state='VISIBLE'",
    ),
    "gift": ("user", "sender_id", "recipient_id", "created_at", "commerce.gift_sends where state='COMMITTED'"),
}


def seeded_users(root: Path) -> dict[str, dict[str, Any]]:
    """Only synthetic people: a real account in the local database never enters a dataset."""
    out: dict[str, dict[str, Any]] = {}
    for name in worlds(root):
        for u in read_rows(root / name / "world", "users"):
            row = {f: u[f] for f in ("id", "age_band", "interests", "created_at")}
            out[u["id"]] = {**row, "lang": u["write_lang"]}
    return out


def interactions(home: Path, t: Target, users: dict[str, Any], log: Log) -> dict[str, Any]:
    out = Sets(home, "interactions")
    cuts: dict[str, list[float]] = {}
    for ev, (item, u, i, at, src) in EVENTS.items():
        epoch = f"extract(epoch from {at})::bigint"
        q = t.query(f"select percentile_disc(array[0.8,0.9]) within group (order by {epoch}) from {src}")[0][0]
        cuts[ev] = [float(x) for x in q.strip("{}").split(",")]
        for a, b, ts in stream(t, f"select {u}, {i}, {epoch} from {src}"):
            if a not in users or (item == "user" and b not in users):
                continue
            s = SPLITS[bisect.bisect_left(cuts[ev], float(ts))]
            out.add(s, {"user": a, "item": b, "item_type": item, "event": ev, "ts": int(ts)}, "event")
        log(f"interactions: {ev} done")
    res = out.close()
    res["time_cuts"] = cuts
    return res


def feed(home: Path, t: Target, users: dict[str, Any], log: Log) -> dict[str, Any]:
    """SIMULATED feed visits: each seeded reaction is a click among glints that were not clicked.

    Not logged behaviour. It gives a ranker negatives and positions; a model trained on it
    learns this simulator's taste function, so use it to test a pipeline, not to claim lift."""
    out = Sets(home, "feed")
    topics: dict[str, list[str]] = defaultdict(list)
    for g, k in stream(t, "select glint_id, topic_key from publishing.glint_topics"):
        topics[g].append(k)
    glints: list[dict[str, Any]] = []
    for g, a, f, ts, c in stream(
        t,
        "select id, author_user_id, format, extract(epoch from published_at)::bigint, caption from publishing.glints "
        "where published_at is not null and removed_at is null order by published_at",
    ):
        if a in users:
            caption = c.replace("\\n", "\n")
            glints.append({"id": g, "author": a, "format": f, "ts": int(ts), "topics": topics[g], "caption": caption})
    if not glints:
        raise RuntimeError("no published glints")
    index = {str(g["id"]): n for n, g in enumerate(glints)}
    when = [int(g["ts"]) for g in glints]
    write_side(home / "feed", "glints", ({"idx": n, **g} for n, g in enumerate(glints)))
    write_side(home / "feed", "users", users.values())
    follows: dict[str, set[str]] = defaultdict(set)
    for a, b in stream(t, "select follower_id, followee_id from identity.user_follows where state='ACCEPTED'"):
        follows[a].add(b)
    liked: dict[str, set[int]] = defaultdict(set)
    acts: list[tuple[int, str, int]] = []
    total = int(t.query("select count(*) from publishing.glint_reactions")[0][0])
    picker, keep = random.Random(SEED), VISITS / max(1, total)  # a sample: one visit per reaction would be too many
    sql = "select user_id, glint_id, extract(epoch from created_at)::bigint from publishing.glint_reactions"
    for u, g, ts in stream(t, sql):
        if u in users and g in index:
            if picker.random() < keep:
                acts.append((int(ts), u, index[g]))
            liked[u].add(index[g])
    acts.sort()
    c1, c2 = acts[int(len(acts) * 0.8)][0], acts[int(len(acts) * 0.9)][0]
    r = random.Random(SEED)
    wants = {u: {i.rsplit(".", 1)[-1] for i in v["interests"]} | set(v["interests"]) for u, v in users.items()}
    appeal = [r.gauss(0, 0.6) for _ in glints]
    shown = clicks = 0
    for at, u, hit in acts:
        hi = max(bisect.bisect_right(when, at), hit + 1)
        slate = {hit}
        for _ in range(FEED * 3):
            if len(slate) >= FEED:
                break
            back = int(r.expovariate(1 / 1500)) if r.random() < 0.7 else r.randrange(hi)
            n = max(0, hi - 1 - back)
            if n not in liked[u]:
                slate.add(n)
        order = sorted(slate)
        r.shuffle(order)
        items = []
        for pos, n in enumerate(order):
            post = glints[n]
            z = -2.6 + appeal[n] - 0.09 * pos
            z += 1.3 * any(k in wants[u] for k in post["topics"]) + 0.9 * (post["author"] in follows[u])
            click = n == hit or r.random() < 1 / (1 + math.exp(-z))
            dwell = min(int(r.lognormvariate(8.6 if click else 6.6, 0.7)), 120_000)
            items.append({"g": n, "pos": pos, "click": click, "dwell_ms": dwell, "react": n == hit})
            shown += 1
            clicks += click
        out.add("train" if at < c1 else "val" if at < c2 else "test", {"user": u, "ts": at, "items": items})
    res = out.close()
    res |= {"impressions": shown, "clicks": clicks, "glints": len(glints), "simulated": True, "time_cuts": [c1, c2]}
    log(f"feed: {shown} impressions")
    return res


CARD = """# GLITCH training datasets (local)

Built {at} by `worldseed train export`. **All synthetic. Human review: NOT_RUN.** Not uploaded anywhere.

| Dataset | Rows | Train | Val | Test |
|---|---:|---:|---:|---:|
{table}

## What each one is for, and its limit

- `text_labels`: distinct composer messages with intent, sentiment, topic, spam. The labels come from the grammar that wrote the text: **test accuracy here overstates real accuracy.** Pre-train on it, measure on `teacher_labels`.
- `teacher_labels`: chat written by a local model, labelled by a second pass of the same model. Noisy, but not a grammar's labels. Its intent names differ from `text_labels`.
- `moderation`: ok / spam / insult / harassment / threat, with hard negatives; only rows where writer and judge agree. `moderation_disputed` holds the rest. Hate speech against groups is absent on purpose: use a licensed public corpus (for example ViHSD, after checking its licence).
- `retrieval_qa`: questions over planted facts (five phrasings each), the answering messages, outdated answers, same-channel negatives. `answerable=false` rows teach refusing.
- `chat_qa`, `chat_summary`, `translation`: model-written, for distillation and evaluation of Ask, Catch-up and Interpreter.
- `interactions`: joins, follows, friendships, reactions, bookmarks, comments, gifts; split by time.
- `rec_community`: one row per join with four popular communities the person never joined (two-tower / BPR training); side tables hold community and people features.
- `rec_friend`: pairs labelled friend or not, with features known before the time cut (people you may know).
- `user_outcome`: per person, a month of history and what happened in the next 30 days (active, pays). The simulator has no real churn process: use it to test a pipeline.
- `notification_open`: was a notification read within the hour.
- `feed`: **simulated** visits around the seeded reactions (positions, clicks, dwell). For pipeline tests only.

Splits never share a community, writing batch, channel or period. Accounts that WorldSeed did not create are left out.
"""


def export(root: Path, t: Target, log: Log, only: list[str] | None = None) -> dict[str, Any]:
    home = root / "train" / "datasets"
    home.mkdir(parents=True, exist_ok=True)
    raw = root / "train" / "raw"
    man_path = home / "manifest.json"
    man: dict[str, Any] = json.loads(man_path.read_text(encoding="utf8"))["datasets"] if man_path.exists() else {}
    cache: dict[str, dict[str, Any]] = {}

    def users() -> dict[str, dict[str, Any]]:
        if not cache:
            cache.update(seeded_users(root))
        return cache

    steps: dict[str, Callable[[], dict[str, Any]]] = {
        "text_labels": lambda: text_labels(root, home, log),
        "moderation": lambda: moderation(home, raw, log),
        "teacher_labels": lambda: llm_rows(home, raw, "teacher", "teacher_labels", "intent", "sentiment", "lang"),
        "chat_qa": lambda: llm_rows(home, raw, "qa", "chat_qa", "lang"),
        "chat_summary": lambda: llm_rows(home, raw, "summary", "chat_summary", "lang"),
        "translation": lambda: llm_rows(home, raw, "translate", "translation", "from"),
        "retrieval_qa": lambda: retrieval(root, home, log),
        "interactions": lambda: interactions(home, t, users(), log),
        "feed": lambda: feed(home, t, users(), log),
        "rec_community": lambda: train_rec.rec_community(
            home, t, users(), train_rec.community_table(root, worlds(root)), log
        ),
        "rec_friend": lambda: train_rec.rec_friend(home, t, users(), log),
        "user_outcome": lambda: train_rec.user_outcome(home, t, users(), log),
        "notification_open": lambda: train_rec.notification_open(home, t, users(), log),
    }
    if only and (bad := set(only) - set(steps)):
        raise SystemExit(f"unknown datasets {sorted(bad)}; choose from {list(steps)}")
    for name, step in steps.items():
        if only and name not in only:
            continue
        man[name] = step()
        log(f"{name}: {json.dumps(man[name]['rows'])}")
        doc = {"built": time.strftime("%Y-%m-%d %H:%M:%S"), "human_review": "NOT_RUN", "datasets": man}
        man_path.write_text(json.dumps(doc, ensure_ascii=False, indent=1), encoding="utf8")
    table = "\n".join(
        f"| `{k}` | {v['total']:,} | " + " | ".join(f"{v['rows'].get(s, 0):,}" for s in SPLITS) + " |"
        for k, v in man.items()
    )
    card = CARD.format(at=time.strftime("%Y-%m-%d %H:%M"), table=table)
    (home / "DATASET_CARD.md").write_text(card, encoding="utf8")
    return {k: v["total"] for k, v in man.items()}
