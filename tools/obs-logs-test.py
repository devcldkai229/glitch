"""End-to-end test of the log pipeline (GL-ADR-061) in throwaway containers.

  python tools/obs-logs-test.py

Starts the repository's own Collector and Loki configuration on a private
network, writes sample service logs, and checks what arrives: contract lines
with their labels, a Go panic and a Python traceback as one record each, rows
of a database error masked, secret-looking records dropped, and the log alerts
firing. Alerts go to a dead address: nothing reaches Slack. Docker only;
about 90 seconds. tools/obs-verify.py runs it with --logs.
"""

import glob
import json
import os
import re
import subprocess
import sys
import tempfile
import time
import urllib.error
import urllib.parse
import urllib.request

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
OBS = os.path.join(ROOT, "deploy", "docker", "observability").replace("\\", "/")
NET, LOKI, OTEL = "glitch-logtest", "glitch-logtest-loki", "glitch-logtest-otel"
PORT, METRICS = 13199, 13198
TRACE_ID = "4bf92f3577b34da6a3ce929d0e0e4736"


def docker(*args, check=True):
    return subprocess.run(["docker", *args], check=check, capture_output=True, text=True, encoding="utf-8")


def cleanup():
    docker("rm", "-f", OTEL, LOKI, check=False)
    docker("network", "rm", NET, check=False)


def get(path):
    with urllib.request.urlopen(f"http://127.0.0.1:{PORT}{path}", timeout=5) as r:
        return json.load(r)


def query(q):
    qs = urllib.parse.urlencode({"query": q, "limit": 100, "since": "1h"})
    out = []
    for s in get(f"/loki/api/v1/query_range?{qs}")["data"]["result"]:
        out += [(s["stream"], line) for _, line in s["values"]]
    return out


def until(fn, seconds, step=2):
    end = time.monotonic() + seconds
    while time.monotonic() < end:
        try:
            v = fn()
            if v:
                return v
        except OSError:
            pass
        time.sleep(step)
    return None


def dashboard_queries():
    """Runs each provisioned Loki query; returns the ones Loki refuses."""
    bad = []
    values = {"$service": ".+", "$level": ".+", "$search": "", "$id": TRACE_ID, "$__auto": "1m", "$__range": "1h"}
    for p in sorted(glob.glob(OBS + "/grafana/dashboards/*.json")):
        with open(p, encoding="utf-8") as f:
            panels = json.load(f)["panels"]
        for panel in panels:
            for t in panel.get("targets", []):
                if (t.get("datasource") or {}).get("uid") != "loki":
                    continue
                q = t["expr"]
                for k, v in values.items():
                    q = q.replace(k, v)
                path = "/loki/api/v1/query" if t.get("queryType") == "instant" else "/loki/api/v1/query_range"
                try:
                    found = get(path + "?" + urllib.parse.urlencode({"query": q}))["data"]["result"]
                    if panel["title"].startswith("Every line of this trace_id") and not found:
                        bad.append("lookup by trace_id finds nothing")
                    if panel["title"].startswith("Most repeated") and not any(r["metric"].get("message") for r in found):
                        bad.append("repeated messages carry no message")
                except urllib.error.HTTPError as e:
                    bad.append(f"{panel['title']}: {e.read().decode()[:200]}")
    return bad


def line(service, unit, level, msg, **extra):
    now = time.strftime("%Y-%m-%dT%H:%M:%S", time.gmtime()) + ".000Z"
    return json.dumps({"time": now, "level": level, "msg": msg, "service": service, "unit": unit, **extra}) + "\n"


JWT = "eyJ" + "hbGciOiJSUzI1NiJ9" + ".eyJzdWIiOiJ4eHh4eHgifQ" + ".c2lnbmF0dXJlLXZhbHVl"  # a made-up token
PANIC = "panic: runtime error: index out of range [3]\n\ngoroutine 1 [running]:\nmain.main()\n\t/app/main.go:12 +0x1d\nexit status 2\n"
TRACE = (
    'Traceback (most recent call last):\n  File "main.py", line 3, in <module>\n    run()\n'
    "asyncpg.CheckViolationError: new row violates check\nDETAIL:  Failing row contains (private words).\n"
)


def main():
    results = []

    def check(name, ok):
        results.append(bool(ok))
        print(f"{'PASS' if ok else 'FAIL'}  {name}")

    cleanup()
    logs = tempfile.mkdtemp(prefix="glitch-logtest-")
    try:
        docker("network", "create", NET)
        docker("run", "-d", "--name", LOKI, "--network", NET, "--network-alias", "loki", "-p", f"127.0.0.1:{PORT}:3100",
               "-v", f"{OBS}/loki.yaml:/etc/loki/config.yaml:ro", "-v", f"{OBS}/loki-rules:/etc/loki/rules:ro",
               "grafana/loki:3.2.1", "-config.file=/etc/loki/config.yaml")
        docker("run", "-d", "--name", OTEL, "--network", NET, "-p", f"127.0.0.1:{METRICS}:8888", "--user", "0:0", "-e", "TRACE_SAMPLE_PERCENT=100",
               "--tmpfs", "/var/lib/otelcol/queue", "-v", f"{OBS}/otel-collector.yaml:/etc/otelcol/config.yaml:ro",
               "-v", f"{logs}:/logs:ro", "otel/opentelemetry-collector-contrib:0.111.0", "--config=/etc/otelcol/config.yaml")
        check("Loki is ready with the rule file", until(lambda: "logs" in json.dumps(get("/prometheus/api/v1/rules")), 60))
        # The Collector reads files from their end: create them, then append.
        files = {n: os.path.join(logs, n) for n in ("messaging.err.log", "moderation-worker.err.log")}
        for p in files.values():
            open(p, "w", encoding="utf-8").close()
        time.sleep(4)
        with open(files["messaging.err.log"], "a", encoding="utf-8", newline="\n") as f:
            f.write(line("messaging", "api", "WARN", "http", trace_id=TRACE_ID, span_id="00f067aa0ba902b7"))
            f.write(line("messaging", "api", "ERROR", "db failed", reason=f"token {JWT}"))
            f.write(line("messaging", "api", "ERROR", "db failed", reason="postgres://app:hunter22@db:5432/x refused"))
            f.write(PANIC)
        with open(files["moderation-worker.err.log"], "a", encoding="utf-8", newline="\n") as f:
            f.write(line("moderation", "worker", "INFO", "moderation worker started"))
            f.write(TRACE)
        until(lambda: len(query('{service_name=~".+"}')) >= 4, 40)
        time.sleep(3)
        rows = query('{service_name=~".+"}')
        by = {s: [(st, ln) for st, ln in rows if st["service_name"] == s] for s in {st["service_name"] for st, _ in rows}}
        text = json.dumps(rows)
        http = [st for st, ln in by.get("messaging", []) if ln == "http"]
        check("contract line: service, unit, severity and trace id", http and http[0]["service_instance_unit"] == "api"
              and http[0]["severity_text"] == "WARN" and http[0]["trace_id"] == TRACE_ID)
        panic = [(st, ln) for st, ln in by.get("messaging", []) if ln.startswith("panic:")]
        check("Go panic: one record, named after its file", len(panic) == 1 and "main.go:12" in panic[0][1] and panic[0][0].get("crash") == "true")
        tb = [(st, ln) for st, ln in by.get("moderation-worker", []) if ln.startswith("Traceback")]
        check("Python traceback: one record, database row masked", len(tb) == 1 and "CheckViolationError" in tb[0][1] and "private words" not in text)
        check("records carrying a token or a password in a URL are dropped", "eyJ" not in text and "hunter22" not in text)
        with urllib.request.urlopen(f"http://127.0.0.1:{METRICS}/metrics", timeout=5) as r:
            counted = re.findall(r"^(otelcol_processor_filter_logs_filtered\S*) (\S+)$", r.read().decode(), re.M)
        check("the drops are counted for alert SecretInLogs", counted and float(counted[0][1]) == 2)
        bad = dashboard_queries()
        check("every Loki query of the dashboards runs" + (f": {bad}" if bad else ""), not bad)
        fired = until(lambda: "ServiceCrashLogged" in json.dumps(get("/prometheus/api/v1/alerts")), 80, 3)
        check("alert ServiceCrashLogged fires", fired)
        if not all(results):
            print(docker("logs", "--tail", "15", OTEL, check=False).stderr)
            for st, ln in rows:
                print("  ", {k: st[k] for k in ("service_name", "crash", "severity_text") if k in st}, ln[:120].replace("\n", " | "))
    finally:
        cleanup()
    sys.exit(0 if all(results) else 1)


if __name__ == "__main__":
    main()
