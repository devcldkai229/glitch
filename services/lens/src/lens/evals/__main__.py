"""python -m lens.evals {retrieval,answers} --dataset services/lens/evals/lens-eval-v1.json

retrieval: score a ranking produced by Search (`python -m search.evals.lens_retrieval`).
answers:   run the generation stage on every case and score it (local model by default).
"""

from __future__ import annotations

import argparse
import asyncio
import json
import sys
from dataclasses import asdict
from pathlib import Path

from glitch_ai.providers.registry import ProviderRegistry, RegistryConfig
from lens.config import SERVICE_ROOT
from lens.evals import scoring
from lens.evals.answers import ask_service, run_case
from lens.evals.dataset import load


def _retrieval(args: argparse.Namespace) -> int:
    data = load(args.dataset)
    ranked = json.loads(Path(args.ranked).read_text(encoding="utf-8"))["ranked"]
    out = {
        "dataset": data.version,
        "k": args.k,
        "overall": asdict(scoring.retrieval(data.cases, ranked, args.k)),
        "by_tag": {t: asdict(s) for t, s in scoring.retrieval_by_tag(data.cases, ranked, args.k).items()},
    }
    print(json.dumps(out, indent=1))
    return 0


def _write_jsonl(path: str, rows: list[dict[str, object]]) -> None:
    Path(path).write_text("".join(json.dumps(r, ensure_ascii=False) + "\n" for r in rows), encoding="utf-8")


async def _answers(args: argparse.Namespace) -> int:
    if args.scope != "local" and not args.allow_cloud:
        print("scope cloud uses the lens.ask profile (may be a paid provider): pass --allow-cloud", file=sys.stderr)
        return 2
    data = load(args.dataset)
    profiles = args.profiles or str(SERVICE_ROOT / "config" / "ai-profiles.yaml")
    ask = ask_service(ProviderRegistry(RegistryConfig.load(profiles)))
    cases = [c for c in data.cases if not args.only or c.id in args.only]
    results = {}
    for c in cases:
        results[c.id] = await run_case(ask, c, data, args.scope)
        print(f"{c.id} {results[c.id]['status']}", file=sys.stderr)
    if args.out:
        await asyncio.to_thread(_write_jsonl, args.out, list(results.values()))
    print(json.dumps({"dataset": data.version, "scope": args.scope, **scoring.summary(cases, results)}, indent=1))
    return 0


def main(argv: list[str] | None = None) -> int:
    ap = argparse.ArgumentParser(prog="python -m lens.evals")
    sub = ap.add_subparsers(dest="cmd", required=True)
    r = sub.add_parser("retrieval", help="score a ranking from Search")
    r.add_argument("--dataset", required=True)
    r.add_argument("--ranked", required=True, help='JSON {"ranked": {case_id: [chunk ids, best first]}}')
    r.add_argument("--k", type=int, default=5)
    a = sub.add_parser("answers", help="run and score the generation stage")
    a.add_argument("--dataset", required=True)
    a.add_argument("--scope", choices=("local", "cloud"), default="local")
    a.add_argument("--allow-cloud", action="store_true")
    a.add_argument("--profiles", help="ai-profiles.yaml (default: the service's)")
    a.add_argument("--only", nargs="*", help="case ids")
    a.add_argument("--out", help="write per-case results (JSONL)")
    args = ap.parse_args(argv)
    if args.cmd == "retrieval":
        return _retrieval(args)
    return asyncio.run(_answers(args))


if __name__ == "__main__":
    raise SystemExit(main())
