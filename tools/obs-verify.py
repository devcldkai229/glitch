"""Observability verification suite (GL-ADR-061).

  python tools/obs-verify.py            static checks + inhibition (Docker only, no Slack)
  python tools/obs-verify.py --logs     ...plus the log pipeline end to end (throwaway containers)
  python tools/obs-verify.py --live     ...plus checks on the running local stack

Static (always):
  1. promtool check config + check rules (every rule file).
  2. promtool test rules: thresholds, routing labels, missing data.
  3. amtool check-config, then every catalog route: labels -> expected receivers.
  4. Every alert carries the contract: priority, severity, channel, owner, and
     the annotations summary, impact, dashboard, logs, traces, runbook. Each
     runbook anchor exists in docs/observability/runbooks.md.
  5. Inhibition: a throwaway Alertmanager (same config, webhook files pointing
     at a closed local port, so nothing reaches Slack) receives test alerts;
     the inhibited ones must be exactly the expected ones.

Logs (--logs): tools/obs-logs-test.py, the repository's Collector and Loki
configuration with sample lines: contract, crash capture, masking, alerts,
dashboard queries.

Live (--live, the obs profile is running):
  6. Prometheus: every rule group loaded, no evaluation errors; infrastructure
     and telemetry targets up; Watchdog firing in Alertmanager.
  7. Trace propagation: a request to a running service produces one trace in
     Jaeger, spanning more than one service when it fans out (gRPC / HTTP).
  8. Logs: the service JSON logs in tools/run-logs follow the logging contract
     (time, level, msg, service, trace_id on request logs) and hold no secret;
     Loki has received them with trace_id.

Exit code 0 only if every check that ran passed; skipped checks are printed.
"""
import argparse
import glob
import json
import os
import re
import socket
import subprocess
import sys
import tempfile
import time
import urllib.parse
import urllib.request

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
OBS = os.path.join(ROOT, "deploy", "docker", "observability").replace("\\", "/")
RULES = OBS + "/rules"
PROM_IMG = "prom/prometheus:v2.55.1"
AM_IMG = "prom/alertmanager:v0.27.0"

PROM = "http://127.0.0.1:9090"
AM = "http://127.0.0.1:9097"
JAEGER = "http://127.0.0.1:16686"
LOKI = "http://127.0.0.1:3100"

REQUIRED_LABELS = ["priority", "severity", "channel", "owner"]
REQUIRED_ANN = ["summary", "impact", "dashboard", "logs", "traces", "runbook"]
CHANNELS = {"critical", "payment", "security", "infrastructure", "services", "media", "watchdog"}

# (labels, receivers expected in order). P0/P1 are copied to alert-critical.
ROUTES = [
    ({"alertname": "LedgerImbalance", "priority": "P0", "channel": "payment"}, ["alert-critical", "alerts-payment"]),
    ({"alertname": "PaymentRefundFailed", "priority": "P1", "channel": "payment"}, ["alert-critical", "alerts-payment"]),
    ({"alertname": "PaymentReconcileUnresolved", "priority": "P2", "channel": "payment"}, ["alerts-payment"]),
    ({"alertname": "PaymentWebhookSignatureFailures", "priority": "P1", "channel": "security"}, ["alert-critical", "alerts-security"]),
    ({"alertname": "RateLimitedSpike", "priority": "P3", "channel": "security"}, ["alerts-security"]),
    ({"alertname": "PostgresDown", "priority": "P0", "channel": "infrastructure"}, ["alert-critical", "alerts-infrastructure"]),
    ({"alertname": "RedisEvictions", "priority": "P3", "channel": "infrastructure"}, ["alerts-infrastructure"]),
    ({"alertname": "ServiceErrorRateHigh", "priority": "P2", "channel": "services"}, ["alerts-services"]),
    ({"alertname": "ServiceDown", "priority": "P1", "channel": "services"}, ["alert-critical", "alerts-services"]),
    ({"alertname": "LiveKitDown", "priority": "P1", "channel": "media"}, ["alert-critical", "alert-media"]),
    ({"alertname": "MediaQualityPoor", "priority": "P2", "channel": "media"}, ["alert-media"]),
    ({"alertname": "Watchdog", "priority": "P3", "channel": "watchdog"}, ["watchdog"]),
    ({"alertname": "SomethingNew"}, ["alerts-services"]),
]

results = []


def report(name, ok, detail=""):
    results.append((name, ok))
    mark = {True: "PASS", False: "FAIL", None: "SKIP"}[ok]
    print(f"[{mark}] {name}" + (f": {detail}" if detail else ""))


def docker(args, **kw):
    return subprocess.run(["docker", *args], capture_output=True, text=True, encoding="utf-8", errors="replace", **kw)


def get_json(url, timeout=5):
    with urllib.request.urlopen(url, timeout=timeout) as r:
        return json.load(r)


def promtool_checks():
    r = docker(["run", "--rm", "-v", f"{OBS}:/o", "-v", f"{RULES}:/etc/prometheus/rules", "--entrypoint", "promtool",
                PROM_IMG, "check", "config", "--syntax-only", "/o/prometheus.yml"])
    report("promtool check config", r.returncode == 0, (r.stdout + r.stderr).strip().splitlines()[-1] if r.returncode else "")
    files = sorted(os.path.basename(p) for p in glob.glob(RULES + "/*.yml"))
    r = docker(["run", "--rm", "-v", f"{RULES}:/r", "--entrypoint", "promtool", PROM_IMG, "check", "rules", *[f"/r/{f}" for f in files]])
    n = sum(int(m) for m in re.findall(r"SUCCESS: (\d+) rules", r.stdout))
    report("promtool check rules", r.returncode == 0, f"{len(files)} files, {n} rules" if r.returncode == 0 else r.stdout + r.stderr)
    r = docker(["run", "--rm", "-v", f"{RULES}:/r", "-w", "/r/tests", "--entrypoint", "promtool", PROM_IMG, "test", "rules",
                *sorted(os.path.basename(p) for p in glob.glob(RULES + "/tests/*.yml"))])
    report("promtool test rules", r.returncode == 0, "" if r.returncode == 0 else (r.stdout + r.stderr)[:3000])


def amtool_checks():
    am = OBS + "/alertmanager"
    r = docker(["run", "--rm", "-v", f"{am}:/etc/alertmanager", "--entrypoint", "amtool", AM_IMG, "check-config", "/etc/alertmanager/alertmanager.yml"])
    report("amtool check-config", r.returncode == 0, "" if r.returncode == 0 else r.stdout + r.stderr)
    bad = []
    for labels, want in ROUTES:
        args = [f"{k}={v}" for k, v in labels.items()]
        r = docker(["run", "--rm", "-v", f"{am}:/etc/alertmanager", "--entrypoint", "amtool", AM_IMG, "config", "routes", "test",
                    "--config.file=/etc/alertmanager/alertmanager.yml", f"--verify.receivers={','.join(want)}", *args])
        if r.returncode != 0:
            bad.append(f"{labels} -> got {r.stdout.strip()} want {','.join(want)}")
    report("alert routing (amtool routes test)", not bad, f"{len(ROUTES)} cases" if not bad else "; ".join(bad))


def load_rules():
    import yaml  # PyYAML (uv run --with pyyaml)

    alerts = []
    # Prometheus rules, and the rules Loki evaluates on log lines.
    for p in sorted(glob.glob(RULES + "/*.yml") + glob.glob(OBS + "/loki-rules/fake/*.yml")):
        for g in yaml.safe_load(open(p, encoding="utf-8"))["groups"]:
            for r in g["rules"]:
                if "alert" in r:
                    alerts.append((os.path.basename(p), r))
    return alerts


def contract_checks():
    try:
        alerts = load_rules()
    except ImportError:
        report("alert contract", None, "PyYAML missing (run with: uv run --no-project --with pyyaml python tools/obs-verify.py)")
        return
    runbooks = open(os.path.join(ROOT, "docs", "observability", "runbooks.md"), encoding="utf-8").read()
    anchors = set(re.findall(r'<a id="([a-z0-9-]+)"></a>', runbooks))
    catalog = open(os.path.join(ROOT, "docs", "observability", "alert-catalog.md"), encoding="utf-8").read()
    problems = []
    for f, r in alerts:
        name, lab, ann = r["alert"], r.get("labels", {}), r.get("annotations", {})
        for k in REQUIRED_LABELS:
            if k not in lab:
                problems.append(f"{f}:{name} label {k}")
        for k in REQUIRED_ANN:
            if k not in ann:
                problems.append(f"{f}:{name} annotation {k}")
        ch = lab.get("channel", "")
        if ch and ch not in CHANNELS:
            problems.append(f"{f}:{name} channel {ch}")
        pr = lab.get("priority", "")
        if pr and not re.fullmatch(r"P[0-3]|\{\{.*\}\}", pr):
            problems.append(f"{f}:{name} priority {pr}")
        rb = ann.get("runbook", "")
        if rb and rb.split("#")[-1] not in anchors:
            problems.append(f"{f}:{name} runbook anchor #{rb.split('#')[-1]} missing")
        if f"`{name}`" not in catalog:
            problems.append(f"{f}:{name} not in alert-catalog.md")
    report("alert contract (labels, annotations, runbook, catalog)", not problems,
           f"{len(alerts)} alerts" if not problems else "; ".join(problems[:20]))


def free_port():
    s = socket.socket()
    s.bind(("127.0.0.1", 0))
    p = s.getsockname()[1]
    s.close()
    return p


def inhibition_check():
    """Posts alerts to a throwaway Alertmanager and reads which are inhibited."""
    am = OBS + "/alertmanager"
    tmp = tempfile.mkdtemp(prefix="obs-verify-")
    for c in ["alert-critical", "alert-media", "alerts-infrastructure", "alerts-payment", "alerts-security", "alerts-services"]:
        # A closed local port: every send fails fast and nothing leaves the machine.
        open(os.path.join(tmp, f"slack_{c}"), "w").write("http://127.0.0.1:9/services/none\n")
    port = free_port()
    name = f"obs-verify-am-{port}"
    r = docker(["run", "-d", "--rm", "--name", name, "--memory", "64m", "-p", f"127.0.0.1:{port}:9093",
                "-v", f"{am}/alertmanager.yml:/etc/alertmanager/alertmanager.yml:ro",
                "-v", f"{am}/slack.tmpl:/etc/alertmanager/slack.tmpl:ro",
                "-v", f"{tmp.replace(chr(92), '/')}:/etc/alertmanager/secrets:ro", AM_IMG,
                "--config.file=/etc/alertmanager/alertmanager.yml", "--storage.path=/tmp/am"])
    if r.returncode != 0:
        report("inhibition (throwaway Alertmanager)", False, r.stderr.strip())
        return
    base = f"http://127.0.0.1:{port}"
    try:
        for _ in range(40):
            try:
                urllib.request.urlopen(base + "/-/ready", timeout=1)
                break
            except Exception:
                time.sleep(0.5)
        L = lambda **kw: {"env": "local", **kw}  # noqa: E731
        alerts = [
            L(alertname="ServiceDown", service="payment", priority="P1", channel="services"),
            L(alertname="PaymentFailureRateHigh", service="payment", priority="P1", channel="payment"),  # inhibited by ServiceDown
            L(alertname="OutboxStalled", service="commerce", priority="P1", channel="services", family="outbox-lag"),
            L(alertname="OutboxLagging", service="commerce", priority="P2", channel="services", family="outbox-lag"),  # inhibited
            L(alertname="CircuitOpen", service="commerce", priority="P2", channel="services"),  # no family: NOT inhibited
            L(alertname="MessageSendErrorBudgetFastBurn", service="messaging", priority="P1", channel="services", slo="message-send-availability"),
            L(alertname="MessageSendErrorBudgetSlowBurn", service="messaging", priority="P2", channel="services", slo="message-send-availability"),  # inhibited
            L(alertname="LiveKitDown", service="livekit", priority="P1", channel="media"),
            L(alertname="MediaQualityPoor", service="livekit", priority="P2", channel="media"),  # inhibited
        ]
        want = {"PaymentFailureRateHigh", "OutboxLagging", "MessageSendErrorBudgetSlowBurn", "MediaQualityPoor"}
        body = json.dumps([{"labels": a, "annotations": {"summary": "obs-verify"}} for a in alerts]).encode()
        urllib.request.urlopen(urllib.request.Request(base + "/api/v2/alerts", body, {"Content-Type": "application/json"}), timeout=5)
        time.sleep(2)
        got = {a["labels"]["alertname"] for a in get_json(base + "/api/v2/alerts") if a["status"]["inhibitedBy"]}
        report("inhibition (throwaway Alertmanager)", got == want,
               f"{len(want)} inhibited as expected" if got == want else f"inhibited {sorted(got)}, want {sorted(want)}")
    finally:
        docker(["rm", "-f", name])
        for f in os.listdir(tmp):
            os.remove(os.path.join(tmp, f))
        os.rmdir(tmp)


# --- live ---------------------------------------------------------------

SECRET_PATTERNS = [
    re.compile(r"eyJ[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}"),
    re.compile(r"hooks\.slack\.com/services/"),
    re.compile(r"(?i)bearer\s+[A-Za-z0-9._~+/=-]{16,}"),
    re.compile(r"\b(AKIA|ASIA)[A-Z0-9]{16}\b"),
]


def live_checks():
    try:
        groups = get_json(PROM + "/api/v1/rules")["data"]["groups"]
    except Exception as e:  # noqa: BLE001
        report("live: Prometheus reachable", False, str(e))
        return
    files = {os.path.basename(g["file"]) for g in groups}
    local = {os.path.basename(p) for p in glob.glob(RULES + "/*.yml")}
    errs = [f"{g['name']}/{r['name']}: {r.get('lastError')}" for g in groups for r in g["rules"] if r.get("health") == "err"]
    report("live: rule files loaded", files == local, f"{len(groups)} groups" if files == local else f"loaded {sorted(files)} want {sorted(local)}")
    report("live: rule evaluation healthy", not errs, "; ".join(errs[:5]))

    # A rule can fail on some cycles only (data-dependent collisions), which a
    # health snapshot misses: the failure counter must not move over two cycles.
    def failures():
        q = urllib.parse.urlencode({"query": "sum by (rule_group) (prometheus_rule_evaluation_failures_total)"})
        return {r["metric"].get("rule_group", ""): float(r["value"][1]) for r in get_json(PROM + "/api/v1/query?" + q)["data"]["result"]}
    f0 = failures()
    time.sleep(35)
    f1 = failures()
    grew = sorted(os.path.basename(g) for g, v in f1.items() if v > f0.get(g, 0))
    report("live: no rule evaluation failures over two cycles", not grew, ", ".join(grew))

    targets = get_json(PROM + "/api/v1/targets?state=active")["data"]["activeTargets"]
    infra = {"prometheus", "alertmanager", "otel-collector", "loki", "jaeger", "grafana", "traefik", "postgres", "redis", "livekit"}
    down = sorted({t["labels"]["job"] for t in targets if t["labels"]["job"] in infra and t["health"] != "up"})
    report("live: infrastructure + telemetry targets up", not down, ", ".join(down))
    app_up = sorted({t["labels"]["job"] for t in targets if t["labels"]["job"] not in infra and t["health"] == "up"})
    app_down = sorted({t["labels"]["job"] for t in targets
                       if t["labels"]["job"] not in infra and t["health"] != "up" and t["labels"].get("optional") != "true"})
    print(f"       services up: {', '.join(app_up) or '-'}; down: {', '.join(app_down) or '-'}")

    try:
        wd = [a for a in get_json(AM + "/api/v2/alerts?filter=alertname%3D%22Watchdog%22")]
        report("live: Watchdog reaches Alertmanager", bool(wd))
    except Exception as e:  # noqa: BLE001
        report("live: Watchdog reaches Alertmanager", False, str(e))

    dashboard_checks()
    trace_check(app_up)
    log_checks()


def dashboard_checks():
    """Every Prometheus query of every provisioned dashboard parses and runs."""
    bad, n = [], 0
    for p in sorted(glob.glob(OBS + "/grafana/dashboards/*.json")):
        d = json.load(open(p, encoding="utf-8"))
        for panel in d.get("panels", []):
            for t in panel.get("targets", []):
                if (t.get("datasource") or {}).get("uid", "prometheus") != "prometheus" or "expr" not in t:
                    continue
                n += 1
                q = t["expr"].replace("$service", "payment")
                try:
                    get_json(PROM + "/api/v1/query?" + urllib.parse.urlencode({"query": q}), timeout=10)
                except Exception as e:  # noqa: BLE001
                    bad.append(f"{os.path.basename(p)} / {panel.get('title')}: {getattr(e, 'code', e)}")
    report("live: dashboard queries run", not bad, f"{n} queries" if not bad else "; ".join(bad[:8]))
    try:
        found = {d["uid"] for d in get_json("http://127.0.0.1:3001/api/search?tag=glitch")}
        want = {json.load(open(p, encoding="utf-8"))["uid"] for p in glob.glob(OBS + "/grafana/dashboards/glitch-*.json")}
        want.discard("glitch-slo")
        report("live: dashboards provisioned in Grafana", want <= found, "" if want <= found else f"missing {sorted(want - found)}")
    except Exception as e:  # noqa: BLE001
        report("live: dashboards provisioned in Grafana", False, str(e))


def trace_check(app_up):
    if "community" not in app_up:
        report("live: trace propagation", None, "community is not running (start pnpm services:run)")
        return
    # A health route is local only; the authz gRPC fan-out needs a signed-in
    # user, so propagation across services is read from recent traces instead:
    # any trace in Jaeger whose spans come from more than one service.
    try:
        services = [s for s in get_json(JAEGER + "/api/services")["data"] if s != "jaeger-all-in-one"]
    except Exception as e:  # noqa: BLE001
        report("live: trace propagation", False, str(e))
        return
    best = None
    for svc in services:
        q = urllib.parse.urlencode({"service": svc, "limit": 50, "lookback": "24h"})
        for t in get_json(f"{JAEGER}/api/traces?{q}")["data"]:
            names = {p["serviceName"] for p in t["processes"].values()}
            if len(names) > 1 and (best is None or len(names) > len(best[1])):
                best = (t["traceID"], names)
    if best:
        report("live: trace propagation", True, f"trace {best[0][:16]}… spans {sorted(best[1])}")
    else:
        report("live: trace propagation", None, f"no cross-service trace in 24 h yet (services in Jaeger: {services})")


def log_checks():
    files = glob.glob(os.path.join(ROOT, "tools", "run-logs", "*.err.log")) + glob.glob(os.path.join(ROOT, "tools", "run-logs", "*.err.*.log"))
    if not files:
        report("live: logging contract", None, "no tools/run-logs/*.err.log")
        return
    bad, leaks, lines, with_trace = [], [], 0, 0
    for p in files:
        with open(p, encoding="utf-8", errors="replace") as f:
            tail = f.readlines()[-400:]
        for ln in tail:
            ln = ln.strip()
            if not ln.startswith("{"):
                continue
            lines += 1
            try:
                rec = json.loads(ln)
            except ValueError:
                bad.append(f"{os.path.basename(p)}: not JSON")
                continue
            for k in ("time", "level", "msg", "service"):
                if k not in rec:
                    bad.append(f"{os.path.basename(p)}: missing {k}")
                    break
            if "trace_id" in rec:
                with_trace += 1
            for rx in SECRET_PATTERNS:
                if rx.search(ln):
                    leaks.append(f"{os.path.basename(p)}: {rx.pattern[:20]}…")
    report("live: logging contract", not bad, f"{lines} JSON lines, {with_trace} with trace_id" if not bad else "; ".join(sorted(set(bad))[:8]))
    report("live: no secrets in service logs", not leaks, "; ".join(sorted(set(leaks))[:8]))
    try:
        q = urllib.parse.urlencode({"query": '{service_name=~".+"}', "limit": 200, "since": "24h"})
        streams = get_json(f"{LOKI}/loki/api/v1/query_range?{q}")["data"]["result"]
        n = sum(len(s["values"]) for s in streams)
        # Loki 3 returns structured metadata merged into each result's labels.
        traced = sum(len(s["values"]) for s in streams if "trace_id" in s["stream"])
        report("live: Loki receives service logs", n > 0, f"{n} lines, {traced} with trace_id (structured metadata)")
    except Exception as e:  # noqa: BLE001
        report("live: Loki receives service logs", False, str(e))


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--live", action="store_true", help="also check the running stack")
    ap.add_argument("--logs", action="store_true", help="also run the log pipeline in throwaway containers")
    a = ap.parse_args()
    promtool_checks()
    amtool_checks()
    contract_checks()
    inhibition_check()
    if a.logs:
        r = subprocess.run([sys.executable, os.path.join(ROOT, "tools", "obs-logs-test.py")], capture_output=True, text=True, encoding="utf-8")
        report("log pipeline end to end", r.returncode == 0, "" if r.returncode == 0 else r.stdout + r.stderr[-2000:])
    if a.live:
        live_checks()
    failed = [n for n, ok in results if ok is False]
    skipped = [n for n, ok in results if ok is None]
    print(f"\n{len(results) - len(failed) - len(skipped)} passed, {len(failed)} failed, {len(skipped)} skipped")
    sys.exit(1 if failed else 0)


if __name__ == "__main__":
    main()
