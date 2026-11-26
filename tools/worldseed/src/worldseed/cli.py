"""worldseed CLI. Every command is local and offline unless it says otherwise."""

from __future__ import annotations

import argparse
import json
import sys
import time
from pathlib import Path

from .core import load_profile

DEFAULT_OUT = Path("E:/glitch-worldseed") if Path("E:/").exists() else Path.home() / "glitch-worldseed"


def _out(args: argparse.Namespace) -> Path:
    return Path(args.out or DEFAULT_OUT) / args.profile.upper()


def _print(obj: object) -> None:
    sys.stdout.buffer.write((json.dumps(obj, ensure_ascii=False, indent=2, default=str) + "\n").encode("utf8"))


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
    args = ap.parse_args()
    {"plan": cmd_plan, "sessions": cmd_sessions, "generate": cmd_generate}[args.cmd](args)


if __name__ == "__main__":
    main()
