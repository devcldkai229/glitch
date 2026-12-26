"""worldseed CLI. Every command is local and offline unless it says otherwise."""

from __future__ import annotations

import argparse
import json
import sys
import time
from pathlib import Path
from typing import Any

from .core import load_profile

DEFAULT_OUT = Path("E:/glitch-worldseed") if Path("E:/").exists() else Path.home() / "glitch-worldseed"


def _out(args: argparse.Namespace) -> Path:
    return Path(args.out or DEFAULT_OUT) / str(args.profile).upper()


def _print(obj: object) -> None:
    sys.stdout.buffer.write((json.dumps(obj, ensure_ascii=False, indent=2, default=str) + "\n").encode("utf8"))
    sys.stdout.flush()


def cmd_plan(args: argparse.Namespace) -> None:
    from .world import World

    p = load_profile(args.profile)
    t0 = time.time()
    w = World(p).build()
    out = _out(args)
    saved = w.save(out)
    from .report import world_report

    rep = world_report(w)
    rep["seconds"] = round(time.time() - t0, 1)
    rep["files"] = {k: v["rows"] for k, v in saved.items()}
    (out / "reports").mkdir(parents=True, exist_ok=True)
    (out / "reports" / "world.json").write_text(json.dumps(rep, ensure_ascii=False, indent=2), encoding="utf8")
    _print(rep)


def cmd_sessions(args: argparse.Namespace) -> None:
    from .sessions import plan_sessions
    from .world import World

    p = load_profile(args.profile)
    out = _out(args)
    t0 = time.time()
    st = plan_sessions(World.load(p, out), out)
    st["seconds"] = round(time.time() - t0, 1)
    (out / "reports").mkdir(parents=True, exist_ok=True)
    (out / "reports" / "sessions.json").write_text(json.dumps(st, indent=2), encoding="utf8")
    _print(st)


def cmd_generate(args: argparse.Namespace) -> None:
    import asyncio

    from .generate import GenConfig, run
    from .world import World

    p = load_profile(args.profile)
    out = _out(args)
    w = World.load(p, out)
    log_path = out / "reports" / "generate.log"
    log_path.parent.mkdir(parents=True, exist_ok=True)

    def log(msg: str) -> None:
        line = f"{time.strftime('%Y-%m-%d %H:%M:%S')} {msg}"
        with open(log_path, "a", encoding="utf8") as f:
            f.write(line + "\n")
        sys.stdout.buffer.write((line + "\n").encode("utf8"))
        sys.stdout.flush()

    cfg = GenConfig(
        model=args.model,
        workers=args.workers,
        max_hours=args.max_hours,
        max_sessions=args.max_sessions,
        select=args.select,
        retry_failed=args.retry_failed,
    )
    res = asyncio.run(run(w, out, cfg, log))
    log("done " + json.dumps(res))
    _print(res)


def cmd_materialize(args: argparse.Namespace) -> None:
    from .materialize import run
    from .world import World

    p = load_profile(args.profile)
    out = _out(args)
    t0 = time.time()
    man = run(World.load(p, out), out, stickers=args.stickers)
    summary = {
        "seconds": round(time.time() - t0, 1),
        "stats": man["stats"],
        "rows": {k: v["rows"] for k, v in man["tables"].items()},
    }
    (out / "reports").mkdir(parents=True, exist_ok=True)
    (out / "reports" / "materialize.json").write_text(
        json.dumps(summary, ensure_ascii=False, indent=2), encoding="utf8"
    )
    _print(summary)


def _target(args: argparse.Namespace) -> Any:
    from .load import Target

    if not args.confirm:
        raise SystemExit("refusing without --confirm (writes to the local database)")
    return Target(args.container, args.db_user, args.db)


def cmd_load(args: argparse.Namespace) -> None:
    from .load import load, preflight

    t = _target(args)
    out = _out(args)
    if not out.name.endswith("-FILL"):  # a fill holds messages of a world that is already loaded
        pf = preflight(t, out)
        _print({"preflight": pf})
        if load_profile(args.profile).composed:
            pf.pop("seed_users_already_present")  # X worlds are meant to sit next to M
        if any(pf.values()):
            raise SystemExit("preflight failed: unload the previous seed first, or resolve the clashes")
    t0 = time.time()
    counts = load(t, out, _print)
    _print({"seconds": round(time.time() - t0, 1), "rows": sum(counts.values())})


def cmd_scale(args: argparse.Namespace) -> None:
    from . import scale

    log = lambda m: _print({"t": time.strftime("%H:%M:%S"), "msg": m})  # noqa: E731
    t0 = time.time()
    root = Path(args.out or DEFAULT_OUT)
    if args.action == "build":
        _print(scale.build(load_profile(args.profile), root, log))
    else:
        _print(scale.fill(load_profile(args.profile), root, _readonly_target(args), log))
    _print({"seconds": round(time.time() - t0)})


def cmd_extras(args: argparse.Namespace) -> None:
    from . import extras

    log = lambda m: _print({"t": time.strftime("%H:%M:%S"), "msg": m})  # noqa: E731
    steps = args.steps.split(",") if args.steps else extras.STEPS
    if unknown := set(steps) - set(extras.STEPS):
        raise SystemExit(f"unknown steps {sorted(unknown)}; choose from {extras.STEPS}")
    _print(extras.run(_target(args), Path(args.out or DEFAULT_OUT), steps, log, again=args.again, turn=args.round))


def cmd_live(args: argparse.Namespace) -> None:
    from . import live

    live.run(
        _target(args),
        Path(args.out or DEFAULT_OUT),
        model=args.model,
        burst=args.burst,
        pause=args.pause,
        max_cycles=args.max_cycles,
        llm_every=args.llm_every,
    )


def cmd_train(args: argparse.Namespace) -> None:
    root = Path(args.out or DEFAULT_OUT)
    if args.action == "write":
        from . import train_write

        quotas = {k: int(v * args.scale) for k, v in train_write.QUOTAS.items()}
        _print(train_write.run(root, model=args.model, quotas=quotas, max_calls=args.max_calls))
    if args.action == "export" or args.max_calls is None:  # a full writing run refreshes the sets it feeds
        from . import train_export

        fed = None if args.action == "export" else "moderation,teacher_labels,chat_qa,chat_summary,translation"
        args.only = args.only or fed
        log = lambda m: _print({"t": time.strftime("%H:%M:%S"), "msg": m})  # noqa: E731
        only = args.only.split(",") if args.only else None
        _print(train_export.export(root, _readonly_target(args), log, only))


def cmd_sync_topics(args: argparse.Namespace) -> None:
    from .load import sync_topics

    _print(sync_topics(_target(args), _out(args)))


def cmd_sync_languages(args: argparse.Namespace) -> None:
    from .load import sync_languages

    _print(sync_languages(_target(args), _out(args)))


def cmd_discovery_backfill(args: argparse.Namespace) -> None:
    from .discovery_backfill import backfill

    _print(backfill(_target(args)))


def cmd_unload(args: argparse.Namespace) -> None:
    from .load import unload

    unload(_target(args), _out(args), _print)


def cmd_accounts(args: argparse.Namespace) -> None:
    from . import accounts

    out = _out(args)
    if args.action == "plan":
        _print(accounts.plan(out, args.count, args.all))
    elif args.action == "subs":
        _print(accounts.subs(out))
    else:
        _print(accounts.unbind(_target(args), out, args.profile))


def cmd_stickers(args: argparse.Namespace) -> None:
    from .stickers import fetch

    root = Path(args.out or DEFAULT_OUT) / "stickers"
    log_path = root / "fetch.log"
    root.mkdir(parents=True, exist_ok=True)

    def log(msg: str) -> None:
        line = f"{time.strftime('%Y-%m-%d %H:%M:%S')} {msg}"
        with open(log_path, "a", encoding="utf8") as f:
            f.write(line + "\n")
        sys.stdout.buffer.write((line + "\n").encode("utf8"))
        sys.stdout.flush()

    if args.action == "fetch":
        _print(fetch(root, log, args.sources.split(",")))
    elif args.action == "shrink":
        from .stickers import shrink

        _print(shrink(root, log))
    elif args.action == "load":
        from .stickers import load

        _print(load(_target(args), root))
    elif args.action == "seed-messages":
        from .stickers import seed_messages

        _print(seed_messages(_target(args), root, Path(args.out or DEFAULT_OUT) / args.profile.upper()))


def _readonly_target(args: argparse.Namespace) -> Any:
    from .load import Target

    return Target(args.container, args.db_user, args.db)  # allowlisted local containers only


def cmd_validate(args: argparse.Namespace) -> None:
    from .validate import run_checks

    res = run_checks(_readonly_target(args))
    _print(res)
    if not res["ok"]:
        raise SystemExit(1)


def cmd_report(args: argparse.Namespace) -> None:
    from .report import generation_report

    out = _out(args)
    rep = generation_report(out)
    (out / "reports" / "generation.json").write_text(json.dumps(rep, ensure_ascii=False, indent=2), encoding="utf8")
    _print(rep)


def cmd_golden(args: argparse.Namespace) -> None:
    from . import golden

    _print(golden.write(_out(args)))


def cmd_audit(args: argparse.Namespace) -> None:
    from . import audit

    _print(audit.write(_readonly_target(args), _out(args)))


def main() -> None:
    ap = argparse.ArgumentParser(prog="worldseed")
    ap.add_argument("--out", help=f"output root (default {DEFAULT_OUT})")
    sub = ap.add_subparsers(dest="cmd", required=True)
    pl = sub.add_parser("plan", help="build the deterministic world (no LLM, no DB)")
    pl.add_argument("--profile", required=True)
    se = sub.add_parser("sessions", help="plan timed sessions with eligible speakers")
    se.add_argument("--profile", required=True)
    ge = sub.add_parser("generate", help="generate dialogues with local Ollama (resumable)")
    ge.add_argument("--profile", required=True)
    ge.add_argument("--model", default="qwen2.5:latest")
    ge.add_argument("--workers", type=int, default=1)
    ge.add_argument("--max-hours", type=float)
    ge.add_argument("--max-sessions", type=int)
    ge.add_argument("--select", help="pilot:N to generate a stratified pilot of ~N messages")
    ge.add_argument("--retry-failed", action="store_true", help="retry sessions that failed every attempt before")
    ma = sub.add_parser("materialize", help="world + accepted sessions -> per-owner table shards (offline)")
    ma.add_argument("--profile", required=True)
    ma.add_argument(
        "--stickers", action="store_true", help="mix catalog stickers into conversations (new profiles only)"
    )
    sc = sub.add_parser(
        "scale", help="composed worlds: build (X1..X3: plan+sessions+rows) | fill (M's silent channels)"
    )
    sc.add_argument("action", choices=["build", "fill"])
    sc.add_argument("--profile", required=True)
    sc.add_argument("--container", default="glitch-postgres")
    sc.add_argument("--db-user", default="glitch")
    sc.add_argument("--db", default="glitch")
    ex = sub.add_parser("extras", help="social graph, money, voice, DMs, Glints next to the loaded worlds")
    ex.add_argument("--steps", help="comma list; default all")
    ex.add_argument("--round", type=int, default=1, choices=[1, 2], help="2 = after X4..X9 joined")
    ex.add_argument("--again", action="store_true", help="run steps that already ran")
    li = sub.add_parser("live", help="keep adding new conversations until <out>/live/STOP exists")
    li.add_argument("--model", default="qwen2.5:7b-instruct")
    li.add_argument("--burst", type=int, default=6, help="composed conversations per model conversation")
    li.add_argument("--pause", type=float, default=2.0)
    li.add_argument("--max-cycles", type=int)
    li.add_argument("--llm-every", type=int, default=1, help="model conversation every N cycles; 0 = composer only")
    tr = sub.add_parser("train", help="training data: write (local model, resumable) | export (datasets with splits)")
    tr.add_argument("action", choices=["write", "export"])
    tr.add_argument("--model", default="qwen2.5:7b-instruct")
    tr.add_argument("--scale", type=float, default=1.0, help="multiply the writing quotas")
    tr.add_argument("--max-calls", type=int)
    tr.add_argument("--only", help="export: comma list of datasets")
    tr.add_argument("--container", default="glitch-postgres")
    tr.add_argument("--db-user", default="glitch")
    tr.add_argument("--db", default="glitch")
    for x in (ex, li):
        x.add_argument("--container", default="glitch-postgres")
        x.add_argument("--db-user", default="glitch")
        x.add_argument("--db", default="glitch")
        x.add_argument("--confirm", action="store_true")
    for name, hlp in (
        ("load", "COPY the materialized rows into a local Postgres container"),
        ("unload", "delete exactly the rows of this profile's manifest"),
        ("sync-topics", "merge settings.topic_keys into loaded seed communities (in place)"),
        ("sync-languages", "set communities.primary_language from the world plan (in place)"),
        ("discovery-backfill", "rebuild Home & Discover read models for the last 14 days of seeded history"),
    ):
        lo = sub.add_parser(name, help=hlp)
        lo.add_argument("--profile", required=True)
        lo.add_argument("--container", default="glitch-postgres")
        lo.add_argument("--db-user", default="glitch")
        lo.add_argument("--db", default="glitch")
        lo.add_argument("--confirm", action="store_true")
    ac = sub.add_parser("accounts", help="demo logins: plan, subs (ids for Identity migrate-accounts), unbind")
    ac.add_argument("action", choices=["plan", "subs", "unbind"])
    ac.add_argument("--profile", required=True)
    ac.add_argument("--count", type=int, default=20)
    ac.add_argument("--all", action="store_true", help="plan every profile that still has a login (not DELETED)")
    ac.add_argument("--container", default="glitch-postgres")
    ac.add_argument("--db-user", default="glitch")
    ac.add_argument("--db", default="glitch")
    ac.add_argument("--confirm", action="store_true")
    st = sub.add_parser("stickers", help="sticker/animated emoji catalog (licensed sources, normalized WebP)")
    st.add_argument("action", choices=["fetch", "shrink", "load", "seed-messages"])
    st.add_argument("--sources", default="vietnamese,noto,inbt,mssgs")
    st.add_argument("--container", default="glitch-postgres")
    st.add_argument("--db-user", default="glitch")
    st.add_argument("--db", default="glitch")
    st.add_argument("--confirm", action="store_true")
    st.add_argument("--profile", default="S", help="seed-messages: which loaded profile to add stickers to")
    for name, hlp in (
        ("validate", "read-only integrity checks of the loaded database (orphans, counters, temporal ACL)"),
        ("audit", "read-only: write docs/schema-mapping.md and schemas/db-schema.json from the live schema"),
    ):
        ro = sub.add_parser(name, help=hlp)
        ro.add_argument("--profile", required=True)
        ro.add_argument("--container", default="glitch-postgres")
        ro.add_argument("--db-user", default="glitch")
        ro.add_argument("--db", default="glitch")
    sub.add_parser("report", help="generation report from the journal (human review: NOT_RUN)").add_argument(
        "--profile", required=True
    )
    sub.add_parser("golden", help="golden questions from the world facts for Search/Ask evaluation").add_argument(
        "--profile", required=True
    )
    args = ap.parse_args()
    cmds = {
        "stickers": cmd_stickers,
        "accounts": cmd_accounts,
        "plan": cmd_plan,
        "sessions": cmd_sessions,
        "generate": cmd_generate,
        "materialize": cmd_materialize,
        "load": cmd_load,
        "unload": cmd_unload,
        "scale": cmd_scale,
        "extras": cmd_extras,
        "live": cmd_live,
        "train": cmd_train,
        "sync-topics": cmd_sync_topics,
        "sync-languages": cmd_sync_languages,
        "discovery-backfill": cmd_discovery_backfill,
        "validate": cmd_validate,
        "audit": cmd_audit,
        "report": cmd_report,
        "golden": cmd_golden,
    }
    cmds[args.cmd](args)


if __name__ == "__main__":
    main()
