"""Run one k6 script under the resource guard and keep its summary.

  uv run --no-project --with psutil python tools/load/run.py watch RATE=200 DURATION=40s
Writes OUT_DIR/results/<script>-<time>.json (k6 summary) and .csv (CPU/RAM).
"""
from __future__ import annotations

import os
import subprocess
import sys
import time

sys.path.insert(0, os.path.dirname(__file__))
from common import K6, OUT_DIR, RESULTS  # noqa: E402


def main() -> None:
    script = sys.argv[1]
    env = dict(a.split("=", 1) for a in sys.argv[2:])
    RESULTS.mkdir(parents=True, exist_ok=True)
    stamp = time.strftime("%Y%m%d-%H%M%S")
    tag = "-".join([script] + [f"{k}{v}" for k, v in env.items()])[:80]
    summary = RESULTS / f"{tag}-{stamp}.json"
    csv = RESULTS / f"{tag}-{stamp}.csv"
    flag = OUT_DIR / f"stop-guard-{stamp}"
    guard = subprocess.Popen([sys.executable, os.path.join(os.path.dirname(__file__), "guard.py"), "--csv", str(csv), "--until", str(flag)],
                             stdout=subprocess.PIPE, text=True)
    k6env = {**os.environ, **env, "LOAD_DIR": str(OUT_DIR).replace("\\", "/"), "K6_NO_USAGE_REPORT": "true"}
    if script == "swarm":  # the Go WebSocket swarm: KEY=VALUE become -key value flags
        cmd = [str(OUT_DIR / "wsswarm.exe"), "-out", str(summary)] + [x for k, v in env.items() for x in (f"-{k.lower()}", v)]
    else:
        cmd = [K6, "run", "--quiet", "--summary-export", str(summary), os.path.join(os.path.dirname(__file__), "k6", f"{script}.js")]
    k6 = subprocess.run(cmd, env=k6env, capture_output=True, text=True)
    flag.touch()
    g_out = guard.communicate(timeout=30)[0]
    tail = "\n".join(k6.stdout.strip().splitlines()[-60:])
    print(tail)
    print(k6.stderr.strip()[-800:])
    print(g_out.strip())
    print(f"summary: {summary}")
    flag.unlink(missing_ok=True)
    raise SystemExit(3 if guard.returncode == 3 else k6.returncode)


if __name__ == "__main__":
    main()
