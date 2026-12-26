"""Resource guard for local load tests: samples CPU and free memory every
second, logs them to a CSV, and kills every k6 process when the machine is
at risk (CPU above --cpu for --hold seconds, or free RAM below --ram GB).
Exit code 3 means it tripped. Usage:
  uv run --no-project --with psutil python tools/load/guard.py --csv out.csv --until stop.flag
"""
from __future__ import annotations

import argparse
import csv
import os
import time

import psutil


def kill_k6() -> int:
    n = 0
    for p in psutil.process_iter(["name"]):
        if (p.info["name"] or "").lower().startswith(("k6", "wsswarm")):
            try:
                p.kill()
                n += 1
            except psutil.Error:
                pass
    return n


def main() -> None:
    ap = argparse.ArgumentParser()
    ap.add_argument("--csv", required=True)
    ap.add_argument("--until", required=True, help="stop when this file exists")
    ap.add_argument("--cpu", type=float, default=90.0)
    ap.add_argument("--hold", type=int, default=8)
    ap.add_argument("--ram", type=float, default=3.0)
    a = ap.parse_args()
    hot = 0
    peak_cpu, low_ram = 0.0, 1e9
    with open(a.csv, "w", newline="") as f:
        w = csv.writer(f)
        w.writerow(["t", "cpu", "free_gb"])
        psutil.cpu_percent(None)
        while not os.path.exists(a.until):
            time.sleep(1)
            cpu = psutil.cpu_percent(None)
            free = psutil.virtual_memory().available / 2**30
            peak_cpu, low_ram = max(peak_cpu, cpu), min(low_ram, free)
            w.writerow([round(time.time(), 1), cpu, round(free, 2)])
            f.flush()
            hot = hot + 1 if cpu > a.cpu else 0
            if hot >= a.hold or free < a.ram:
                killed = kill_k6()
                print(f"GUARD TRIPPED cpu={cpu:.0f}% free={free:.1f}GB -> killed {killed} k6", flush=True)
                open(a.until, "w").close()
                print(f"peak_cpu={peak_cpu:.0f} min_free_gb={low_ram:.1f}")
                raise SystemExit(3)
    print(f"peak_cpu={peak_cpu:.0f} min_free_gb={low_ram:.1f}")


if __name__ == "__main__":
    main()
