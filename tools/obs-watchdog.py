"""External watchdog of the alerting pipeline (GL-ADR-061): a dead man's switch.

Alertmanager cannot report its own death, and Prometheus cannot report that
it stopped evaluating. This script runs outside the stack, so it is the
watcher of the watchers. It checks:

  1. Prometheus answers /-/healthy.
  2. Alertmanager answers /-/healthy.
  3. The always-firing Watchdog alert is active in Alertmanager and was
     refreshed recently. That proves rules are evaluated and delivered.
  4. Alertmanager's Slack sends are not failing
     (alertmanager_notifications_failed_total did not grow since the last run).

On a change from healthy to failing, it posts once to #alert-critical
directly through the Slack webhook. It repeats every hour while the failure
lasts, and posts once more on recovery. State is kept in
tools/run-logs/obs-watchdog.state.json.

The webhook URL is read from deploy/docker/observability/alertmanager/secrets/
slack_alert-critical (falling back to slack_webhook_url). It is never printed.

  python tools/obs-watchdog.py --once            one check (for a scheduled task)
  python tools/obs-watchdog.py                   loop every 60 s
  python tools/obs-watchdog.py --once --dry-run  print what would be posted
  python tools/obs-watchdog.py --self-test       post one test message

Scheduled every minute on Windows (the owner runs this once):
  schtasks /Create /SC MINUTE /MO 1 /TN GLITCH-obs-watchdog /TR "python <repo>\\tools\\obs-watchdog.py --once"
"""
import argparse
import datetime as dt
import json
import os
import re
import sys
import time
import urllib.request

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
SECRETS = os.path.join(ROOT, "deploy", "docker", "observability", "alertmanager", "secrets")
STATE = os.path.join(ROOT, "tools", "run-logs", "obs-watchdog.state.json")
REPEAT = 3600
STALE = 300  # Watchdog not refreshed for 5 min: rule evaluation or delivery has stopped


def http(url, timeout=5):
    with urllib.request.urlopen(url, timeout=timeout) as r:
        return r.status, r.read().decode("utf-8", "replace")


def check(prom, am):
    """Returns a list of problems (empty if the pipeline is healthy) and the failed-sends counter."""
    problems, failed_total = [], None
    for name, url in (("Prometheus", prom), ("Alertmanager", am)):
        try:
            code, _ = http(url + "/-/healthy")
            if code != 200:
                problems.append(f"{name} /-/healthy answered {code}")
        except Exception as e:  # noqa: BLE001
            problems.append(f"{name} unreachable ({type(e).__name__})")
    if not any(p.startswith("Alertmanager") for p in problems):
        try:
            _, body = http(am + "/api/v2/alerts?active=true&filter=alertname%3D%22Watchdog%22")
            alerts = json.loads(body)
            if not alerts:
                problems.append("Watchdog alert is not active in Alertmanager (rules not evaluated, or not delivered)")
            else:
                upd = max(dt.datetime.fromisoformat(a["updatedAt"].replace("Z", "+00:00")) for a in alerts)
                age = (dt.datetime.now(dt.timezone.utc) - upd).total_seconds()
                if age > STALE:
                    problems.append(f"Watchdog alert not refreshed for {int(age)} s")
            _, metrics = http(am + "/metrics")
            failed_total = sum(float(m) for m in re.findall(r'^alertmanager_notifications_failed_total\{[^}]*integration="slack"[^}]*\} (\S+)$', metrics, re.M))
        except Exception as e:  # noqa: BLE001
            problems.append(f"Alertmanager API error ({type(e).__name__})")
    return problems, failed_total


def webhook():
    for name in ("slack_alert-critical", "slack_webhook_url"):
        p = os.path.join(SECRETS, name)
        if os.path.isfile(p):
            url = open(p, encoding="utf-8").read().strip()
            if url.startswith("https://"):
                return url
    return None


def post(text, dry_run):
    if dry_run:
        print("[dry-run] would post to #alert-critical:\n" + text)
        return True
    url = webhook()
    if not url:
        print("obs-watchdog: no Slack webhook file; cannot notify", file=sys.stderr)
        return False
    body = json.dumps({"text": text}).encode()
    try:
        with urllib.request.urlopen(urllib.request.Request(url, body, {"Content-Type": "application/json"}), timeout=10) as r:
            return r.status == 200
    except Exception as e:  # noqa: BLE001
        print(f"obs-watchdog: Slack post failed ({type(e).__name__})", file=sys.stderr)
        return False


def load_state():
    try:
        return json.load(open(STATE, encoding="utf-8"))
    except (OSError, ValueError):
        return {}


def save_state(s):
    os.makedirs(os.path.dirname(STATE), exist_ok=True)
    json.dump(s, open(STATE, "w", encoding="utf-8"))


def once(prom, am, dry_run):
    now = time.time()
    st = load_state()
    problems, failed = check(prom, am)
    prev_failed = st.get("slack_failed_total")
    if failed is not None and prev_failed is not None and failed > prev_failed:
        problems.append(f"Alertmanager failed {int(failed - prev_failed)} Slack notification(s) since the last check")
    if failed is not None:
        st["slack_failed_total"] = failed
    if problems:
        if not st.get("failing") or now - st.get("last_post", 0) >= REPEAT:
            text = (":rotating_light: *[P0] Monitoring pipeline failure · local* (external watchdog)\n"
                    + "\n".join(f"• {p}" for p in problems)
                    + "\n> *Impact:* alerts may not be firing or reaching Slack; the platform is not being watched."
                    + "\n> *Runbook:* `docs/observability/runbooks.md#watchdog`")
            if post(text, dry_run):
                st["last_post"] = now
        st["failing"] = True
        print("FAIL: " + "; ".join(problems))
    else:
        if st.get("failing"):
            post(":white_check_mark: *[RESOLVED] Monitoring pipeline is healthy again · local* (external watchdog)", dry_run)
        st["failing"] = False
        print("OK: Prometheus, Alertmanager and Watchdog healthy")
    if not dry_run:
        save_state(st)
    return not problems


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--prometheus", default="http://127.0.0.1:9090")
    ap.add_argument("--alertmanager", default="http://127.0.0.1:9097")
    ap.add_argument("--once", action="store_true")
    ap.add_argument("--dry-run", action="store_true")
    ap.add_argument("--self-test", action="store_true", help="post one test message to #alert-critical")
    ap.add_argument("--interval", type=int, default=60)
    a = ap.parse_args()
    if a.self_test:
        ok = post(":large_green_circle: *[TEST] GLITCH external watchdog self-test · local*: this channel receives watchdog notices.", a.dry_run)
        print("self-test posted" if ok else "self-test failed")
        sys.exit(0 if ok else 1)
    if a.once:
        sys.exit(0 if once(a.prometheus, a.alertmanager, a.dry_run) else 1)
    while True:
        once(a.prometheus, a.alertmanager, a.dry_run)
        time.sleep(a.interval)


if __name__ == "__main__":
    main()
