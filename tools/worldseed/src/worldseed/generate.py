"""Dialogue generation with a local Ollama model (no network beyond 127.0.0.1).

Accepted sessions are appended to `gen/batch-*.jsonl.zst` with model, prompt
version, prompt hash and raw-output hash; `--resume` skips every session id
already present, so a crash or a stop never duplicates work. LLM output is
treated as untrusted data: parsed into plain text lines, never executed.
"""

from __future__ import annotations

import asyncio
import hashlib
import json
import os
import random
import time
from collections import Counter
from dataclasses import dataclass
from datetime import datetime
from pathlib import Path
from typing import Any
from zoneinfo import ZoneInfo

import httpx

from . import prompts, quality
from .core import rng
from .shards import read_rows
from .world import World, _ts

CHUNK = 12
OLLAMA = os.environ.get("WORLDSEED_OLLAMA_URL", "http://127.0.0.1:11434")
LOCAL_HOSTS = {"127.0.0.1", "localhost", "::1"}


def assert_free_local(url: str) -> None:
    """Hard guard: generation only ever talks to a model on this machine (free, no API billing)."""
    from urllib.parse import urlparse

    host = urlparse(url).hostname or ""
    if host not in LOCAL_HOSTS:
        raise SystemExit(f"refusing non-local model endpoint {host!r}: WorldSeed runs only on local Ollama (free)")


class OllamaDown(Exception):
    pass


@dataclass
class GenConfig:
    model: str = "qwen2.5:latest"
    workers: int = 1
    max_hours: float | None = None
    max_sessions: int | None = None
    select: str | None = None  # "pilot:20000" → stratified sample of ~N messages
    retries: int = 2
    retry_failed: bool = False
    batch_size: int = 200


def iter_journal(gen_dir: Path) -> Any:
    """Accepted sessions from every journal file. A torn last line (power loss,
    kill -9) is skipped, so a crash loses at most the session being written."""
    for path in sorted(gen_dir.glob("journal-*.jsonl")):
        with open(path, encoding="utf8") as f:
            for line in f:
                if not line.endswith("\n"):
                    break  # torn tail
                try:
                    yield json.loads(line)
                except json.JSONDecodeError:
                    continue
    yield from read_rows(gen_dir, "batch")  # compacted shards (if any)


def _failed_ids(gen_dir: Path) -> set[str]:
    path = gen_dir / "failed.jsonl"
    out: set[str] = set()
    if path.exists():
        for line in path.read_text(encoding="utf8").splitlines():
            try:
                out.add(json.loads(line)["session_id"])
            except (json.JSONDecodeError, KeyError):
                continue
    return out


def _done_ids(gen_dir: Path) -> set[str]:
    return {row["session_id"] for row in iter_journal(gen_dir)} if gen_dir.exists() else set()


def _speaker_ctx(w: World, plan: dict[str, Any]) -> list[dict[str, Any]]:
    out = []
    m_by_id = {m.id: m for m in w.memberships if m.community_idx == plan["community_idx"]}
    for s in plan["speakers"]:
        u = w.users[s["user_idx"]]
        m = m_by_id.get(s["membership_id"])
        name = (m.nickname if m and m.nickname else u.first_name or u.display_name)[:30]
        out.append(
            {
                "letter": s["letter"],
                "name": name,
                "age_band": u.age_band,
                "occupation": u.occupation,
                "voice": u.voice,
                "gender": u.gender,
                "write_lang": u.write_lang,
            }
        )
    return out


def select_pilot(plans: list[dict[str, Any]], w: World, n_messages: int, seed: int) -> list[dict[str, Any]]:
    """Stratified by (topic, language, intent) round robin until ~n_messages turns."""
    strata: dict[tuple[str, str, str], list[dict[str, Any]]] = {}
    for p in plans:
        c = w.communities[p["community_idx"]]
        strata.setdefault((c.topic, p["lang"], p["intent"]), []).append(p)
    r = random.Random(seed)
    for v in strata.values():
        r.shuffle(v)
    keys = sorted(strata)
    r.shuffle(keys)
    out: list[dict[str, Any]] = []
    total = 0
    chosen_ids: set[str] = set()
    while total < n_messages and any(strata[k] for k in keys):
        for k in keys:
            if strata[k] and total < n_messages:
                p = strata[k].pop()
                out.append(p)
                chosen_ids.add(p["id"])
                total += p["n_turns"]
    # A thread session needs its anchor: pull anchors in too.
    by_id = {p["id"]: p for p in plans}
    for p in list(out):
        a = p.get("thread_anchor")
        if a and a not in chosen_ids and a in by_id:
            out.append(by_id[a])
            chosen_ids.add(a)
    out.sort(key=lambda p: (p["channel_id"], p["order"]))
    return out


async def _call(
    client: httpx.AsyncClient, model: str, system: str, user: str, n: int, seed: int, temperature: float
) -> tuple[str, dict[str, Any]]:
    body = {
        "model": model,
        "stream": False,
        "messages": [{"role": "system", "content": system}, {"role": "user", "content": user}],
        "options": {
            "temperature": temperature,
            "top_p": 0.92,
            "repeat_penalty": 1.08,
            "seed": seed,
            "num_predict": min(2400, 48 * n + 80),
            "num_ctx": 3072,
        },
        "keep_alive": "30m",
    }
    try:
        r = await client.post(f"{OLLAMA}/api/chat", json=body, timeout=600)
    except (httpx.ConnectError, httpx.ConnectTimeout) as e:
        raise OllamaDown(str(e)) from e
    r.raise_for_status()
    d = r.json()
    return str(d.get("message", {}).get("content", "")), {
        "in": d.get("prompt_eval_count", 0),
        "out": d.get("eval_count", 0),
    }


async def run(w: World, out: Path, cfg: GenConfig, log: Any) -> dict[str, Any]:
    assert_free_local(OLLAMA)
    gen_dir = out / "gen"
    gen_dir.mkdir(parents=True, exist_ok=True)
    done = _done_ids(gen_dir)
    if not cfg.retry_failed:
        done |= _failed_ids(gen_dir)
    plans = [p for p in read_rows(out / "plan", "sessions")]
    if cfg.select and cfg.select.startswith("pilot:"):
        plans = select_pilot(plans, w, int(cfg.select.split(":")[1]), w.p.seed)
    todo = [p for p in plans if p["id"] not in done]
    if cfg.max_sessions:
        todo = todo[: cfg.max_sessions]
    facts = {f.id: f for f in w.facts}
    stats: Counter[str] = Counter()
    # Opened once per run and appended line by line; ASYNC230 accepted.
    reject_log = open(gen_dir / "rejects.jsonl", "a", encoding="utf8")  # noqa: SIM115, ASYNC230
    failed_log = open(gen_dir / "failed.jsonl", "a", encoding="utf8")  # noqa: SIM115, ASYNC230
    run_id = datetime.now().strftime("%Y%m%d-%H%M%S")
    # Durable append-only journal: one fsync'd line per accepted session.
    journal = open(gen_dir / f"journal-{run_id}.jsonl", "a", encoding="utf8", newline="\n")  # noqa: SIM115, ASYNC230
    dedup = quality.MinHashIndex()
    t0 = time.time()
    deadline = t0 + cfg.max_hours * 3600 if cfg.max_hours else None
    queue: asyncio.Queue[dict[str, Any]] = asyncio.Queue()
    for p in todo:
        queue.put_nowait(p)
    lock = asyncio.Lock()
    tokens = Counter[str]()

    stop = asyncio.Event()

    async def worker(client: httpx.AsyncClient) -> None:
        while not queue.empty() and not stop.is_set():
            if deadline and time.time() > deadline:
                return
            plan = queue.get_nowait()
            c = w.communities[plan["community_idx"]]
            ch = w.channels[plan["channel_id"]]
            sp = _speaker_ctx(w, plan)
            fact = facts.get(plan["fact_id"]) if plan.get("fact_id") else None
            local = _ts(plan["start"]).astimezone(ZoneInfo(c.tz))
            ctx = {
                "community_name": c.name,
                "community_desc": c.description[:240],
                "channel_name": ch.name,
                "local_time": local.strftime("%A %d/%m/%Y %H:%M"),
                "speakers": sp,
                "fact": fact.statement.split("|", 1)[1] if fact else None,
            }
            r = rng(w.p.seed, "gen", plan["id"])
            letters = [s["letter"] for s in sp]
            # Long sessions are generated in chunks of ≤ CHUNK lines; each chunk sees the last lines.
            total_n = plan["n_turns"]
            chunks = [min(CHUNK, total_n - i) for i in range(0, total_n, CHUNK)]
            all_turns: list[quality.Turn] = []
            raws: list[str] = []
            system = ""
            attempt_total = 0
            failed = False
            for ci, n_chunk in enumerate(chunks):
                previous = [f"{t.speaker}|{t.text}" for t in all_turns[-6:]] if all_turns else None
                need_fact = fact.keyword if fact and ci == 0 else None
                attempt = 0
                down_since: float | None = None
                got = None
                while attempt <= cfg.retries:
                    system, user = prompts.build(plan, ctx, r, n=n_chunk, previous=previous)
                    if ci == 0 or not fact:
                        pass
                    else:
                        user = user.replace(
                            f"BẮT BUỘC có một tin nhắn nói rõ thông tin này (giữ nguyên ngày/giờ/số): {ctx['fact']}\n",
                            "",
                        )
                        user = user.replace(
                            "MUST include one message that states this clearly "
                            f"(keep dates/times/numbers exact): {ctx['fact']}\n",
                            "",
                        )
                    try:
                        raw, use = await _call(
                            client,
                            cfg.model,
                            system,
                            user,
                            n_chunk,
                            seed=r.randint(1, 2**31 - 1),
                            temperature=0.9 + 0.1 * attempt,
                        )
                        down_since = None
                    except OllamaDown:
                        # Not the session's fault: wait for Ollama without spending a retry.
                        down_since = down_since or time.time()
                        if time.time() - down_since > 600:
                            log("ollama unreachable for 10 min: stopping (progress is saved; rerun to continue)")
                            stop.set()
                            return
                        log("ollama not reachable, retrying in 15s")
                        await asyncio.sleep(15)
                        continue
                    except (httpx.HTTPError, ValueError) as e:
                        stats["http_error"] += 1
                        log(f"ollama error: {type(e).__name__}")
                        attempt += 1
                        await asyncio.sleep(5)
                        continue
                    tokens["in"] += use["in"]
                    tokens["out"] += use["out"]
                    v = quality.check(raw, letters, n_chunk, plan["lang"], need_fact)
                    if v.ok and all_turns:
                        prev_text = {quality.fold(t.text) for t in all_turns}
                        if sum(1 for t in v.turns if quality.fold(t.text) in prev_text) > 1:
                            v.ok = False
                            v.reasons.append("repeats_previous_chunk")
                    if v.ok:
                        got = (v, raw)
                        break
                    attempt += 1
                    attempt_total += 1
                    stats["rejected_attempts"] += 1
                    for reason in v.reasons:
                        stats["reason:" + reason.split(":")[0]] += 1
                    reject_log.write(
                        json.dumps(
                            {"session_id": plan["id"], "chunk": ci, "attempt": attempt, "reasons": v.reasons},
                            ensure_ascii=False,
                        )
                        + "\n"
                    )
                    reject_log.flush()
                if got is None:
                    failed = ci == 0  # keep the accepted prefix of a long session
                    break
                all_turns += got[0].turns
                raws.append(got[1])
            async with lock:
                if not failed and all_turns and dedup.is_dup_and_add("\n".join(t.text for t in all_turns)):
                    failed = True
                    stats["reason:near_duplicate"] += 1
                if failed or not all_turns:
                    stats["failed_sessions"] += 1
                    failed_log.write(json.dumps({"session_id": plan["id"]}) + "\n")
                    failed_log.flush()
                    os.fsync(failed_log.fileno())
                    continue
                v = quality.Verdict(ok=True, turns=all_turns, flags=[] if len(raws) == len(chunks) else ["truncated"])
                raw = "\n".join(raws)
                attempt = attempt_total
                rec = {
                    "session_id": plan["id"],
                    "channel_id": plan["channel_id"],
                    "community_idx": plan["community_idx"],
                    "turns": [{"s": t.speaker, "d": t.delay, "t": t.text} for t in v.turns],
                    "flags": v.flags,
                    "model": cfg.model,
                    "prompt_version": prompts.PROMPT_VERSION,
                    "prompt_hash": prompts.prompt_hash(system),
                    "raw_sha256": hashlib.sha256(raw.encode()).hexdigest(),
                    "attempt": attempt,
                    "generated_at": datetime.now().isoformat(timespec="seconds"),
                }
                journal.write(json.dumps(rec, ensure_ascii=False, separators=(",", ":")) + "\n")
                journal.flush()
                os.fsync(journal.fileno())
                stats["accepted_sessions"] += 1
                stats["accepted_turns"] += len(v.turns)
                n_acc = stats["accepted_sessions"] + stats["failed_sessions"]
                if n_acc % 25 == 0:
                    el = time.time() - t0
                    rate = n_acc / el
                    left = queue.qsize()
                    log(
                        f"{n_acc}/{len(todo)} sessions, {stats['accepted_turns']} msgs, {rate * 3600:.0f} sess/h, "
                        f"{tokens['out'] / el:.0f} tok/s, ETA {left / max(rate, 1e-9) / 3600:.1f} h, "
                        f"rejected attempts {stats['rejected_attempts']}"
                    )

    async with httpx.AsyncClient() as client:
        await asyncio.gather(*[worker(client) for _ in range(cfg.workers)])
    journal.close()
    reject_log.close()
    failed_log.close()
    el = time.time() - t0
    return {
        "todo": len(todo),
        "seconds": round(el),
        "tokens": dict(tokens),
        "tok_per_s": round(tokens["out"] / max(el, 1), 1),
        **stats,
        "already_done": len(done),
        "remaining": queue.qsize(),
    }


def iter_generated(out: Path) -> dict[str, dict[str, Any]]:
    """session_id → accepted session (last write wins)."""
    res: dict[str, dict[str, Any]] = {}
    for row in iter_journal(out / "gen"):
        res[row["session_id"]] = row
    return res
