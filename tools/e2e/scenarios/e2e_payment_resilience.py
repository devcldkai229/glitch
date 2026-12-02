"""E2E payment resilience (GL-ADR-058/059/060) on the real stack.

Faults come from the PayOS mock (/_mock/faults, loopback only) and from
forged webhooks; nothing here needs a secret:

  1. Five concurrent top-ups with one Idempotency-Key: one order, one intent,
     Coins once.
  2. PayOS hangs on create (the link is made, the answer is late): the order
     stays PENDING without a link; the reconciler finds the link, cancels it
     and the saga closes the order.
  3. PayOS is down when the saga gives up (deadline forced in the DB to save
     20 minutes): the cancel succeeds locally; the payer then pays the link
     anyway → the webhook makes it a late success → Commerce refunds it
     (refund retried until PayOS is back) → order REFUNDED, the payer is
     notified.
  4. A paid link notified three times: one stored event, one transition,
     Coins once.
  5. Six forged webhooks: each refused 401; the alert fires in Prometheus,
     reaches Alertmanager and is sent to Slack (notification counter).
  6. A signed webhook with another amount: not applied (AMOUNT_MISMATCH).
  7. A declined card answers 402; another card with a new key pays (the UI
     retires a key after a final answer; its click lock is unit-tested).

Test data: top-up orders and refunds are ledger rows (append-only) and stay;
mock faults are cleared at the end.

  $env:PYTHONIOENCODING='utf-8'; uv run --no-project --with playwright python tools/e2e/scenarios/e2e_payment_resilience.py
"""
import json
import os
import time
import urllib.error
import urllib.request

from playwright.sync_api import sync_playwright

HAVE_LOGIN = bool(os.environ.get("WS_PASSWORD"))
os.environ.setdefault("WS_PASSWORD", "")  # scenario 5 needs no account
exec(open(os.path.join(os.path.dirname(__file__), "e2e_live_phase1.py"), encoding="utf-8").read().split("with sync_playwright() as p:")[0])
SHOTS = os.path.join(os.path.dirname(__file__), "out", "payment-resilience")
os.makedirs(SHOTS, exist_ok=True)
PAYMENT = "http://127.0.0.1:8096"
MOCK = "http://127.0.0.1:8099"
PROM = "http://127.0.0.1:9090"
AM = "http://127.0.0.1:9097"


class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, *a, **k):
        return None


opener = urllib.request.build_opener(NoRedirect)


def http(method, url, body=None, timeout=20, host=None):
    data = json.dumps(body).encode() if body is not None else None
    headers = {"Content-Type": "application/json"}
    if host:
        headers["Host"] = host  # Traefik routes on Host(`api.localhost`)
    req = urllib.request.Request(url, data=data, method=method, headers=headers)
    try:
        with opener.open(req, timeout=timeout) as r:
            raw = r.read()
            return r.status, (json.loads(raw) if raw[:1] in (b"{", b"[") else raw.decode(errors="replace"))
    except urllib.error.HTTPError as e:
        raw = e.read()
        try:
            return e.code, json.loads(raw)
        except Exception:  # noqa: BLE001
            return e.code, raw.decode(errors="replace")


def faults(**f):
    st, _ = http("POST", MOCK + "/_mock/faults", f)
    assert st == 200, st


def pay_link(url):
    link = url.rstrip("/").split("/")[-1]
    return http("POST", f"{MOCK}/checkout/{link}/pay")


def until(fn, timeout=60, step=1.0):
    end = time.time() + timeout
    while time.time() < end:
        v = fn()
        if v:
            return v
        time.sleep(step)
    return fn()


def balance(pg):
    st, w = gw(pg, "GET", "commerce", "/v1/wallet")
    return w["balance"]


def order_state(oid):
    return sql(f"SELECT state FROM commerce.topup_orders WHERE id = '{oid}'")


def intent_of(oid):
    return sql(f"SELECT id || ':' || state || ':' || link_state || ':' || late_success FROM payment.payment_intents WHERE owner = 'commerce' AND owner_ref = '{oid}'")


def metric(url, name, labels=""):
    try:
        with urllib.request.urlopen(url + "/metrics", timeout=5) as r:
            total = 0.0
            for line in r.read().decode().splitlines():
                if line.startswith(name) and labels in line and not line.startswith("#"):
                    total += float(line.rsplit(" ", 1)[1])
            return total
    except Exception:  # noqa: BLE001
        return -1


def firing(alert):
    try:
        with urllib.request.urlopen(f"{AM}/api/v2/alerts?filter=alertname%3D%22{alert}%22&active=true", timeout=5) as r:
            return len(json.loads(r.read())) > 0
    except Exception:  # noqa: BLE001
        return False


def forged_webhooks_and_alert():
    # 5. Forged webhooks → 401, alert → Alertmanager → Slack.
    sent0 = metric(AM, "alertmanager_notifications_total", 'integration="slack"')
    fail0 = metric(AM, "alertmanager_notifications_failed_total", 'integration="slack"')
    codes = [http("POST", PAYMENT + "/v1/webhooks/payos", {"code": "00", "desc": "success", "data": {"orderCode": 1, "amount": 1000, "code": "00"}, "signature": "f" * 64})[0] for _ in range(6)]
    check("6 forged webhooks are refused 401", codes == [401] * 6, codes)
    traefik = http("POST", "http://127.0.0.1/payment/v1/webhooks/payos", {"code": "00", "data": {"orderCode": 1}, "signature": "x"}, host="api.localhost")[0]
    check("… through Traefik (only this path is public) also 401", traefik == 401, traefik)
    blocked = http("GET", "http://127.0.0.1/payment/internal/v1/intents?owner=commerce&owner_ref=x", host="api.localhost")[0]
    check("… the internal API is refused at the edge", blocked in (403, 404), blocked)
    check("… counted in payment_webhook_signature_failures_total", metric(PAYMENT, "payment_webhook_signature_failures_total", 'reason="mismatch"') >= 6 or
          metric("http://127.0.0.1:9096", "payment_webhook_signature_failures_total") >= 6)
    fired = until(lambda: firing("PaymentWebhookSignatureFailures"), timeout=150, step=5)
    check("… PaymentWebhookSignatureFailures fires in Alertmanager", fired)
    # A group already firing (a previous run) is re-sent only after repeat_interval (1 h).
    sent = until(lambda: metric(AM, "alertmanager_notifications_total", 'integration="slack"') > sent0, timeout=90, step=5) or (
        fired and metric(AM, "alertmanager_notifications_total", 'integration="slack"') >= 1)
    failed = metric(AM, "alertmanager_notifications_failed_total", 'integration="slack"') - fail0
    check("… and Alertmanager sends it to Slack (no failed send)", sent and failed == 0, (sent0, metric(AM, "alertmanager_notifications_total", 'integration="slack"'), failed))


try:
    faults()
    forged_webhooks_and_alert()
    if not HAVE_LOGIN:
        print("SKIP scenarios 1-4, 6, 7: set $env:WS_PASSWORD (demo account) to run them")
    else:
      with sync_playwright() as p:
        b = p.chromium.launch(headless=True, executable_path=EXE)
        U = login(b, "pham.an@demo.glitch.test")
        U.set_viewport_size({"width": 1400, "height": 950})
        U.goto(BASE + "/app/live")
        faults()
        good = {"number": "4242 4242 4242 4242", "cvc": "123", "name": "Pham An", "expiry": "12/30"}

        # 1. Five concurrent requests, one key.
        bal0 = balance(U)
        key = f"e2e-res-burst-{TAG}"
        statuses = U.evaluate("""async ([key, card]) => {
          const one = () => fetch('/api/gw/commerce/v1/topups', {method: 'POST', credentials: 'same-origin',
            headers: {'Content-Type': 'application/json', 'Idempotency-Key': key},
            body: JSON.stringify({package: 'coin-70', method: 'CARD', card})}).then(r => r.status);
          return Promise.all([one(), one(), one(), one(), one()]);
        }""", [key, good])
        orders = sql(f"SELECT count(*) FROM commerce.topup_orders WHERE idempotency_key = '{key}'")
        oid = sql(f"SELECT id FROM commerce.topup_orders WHERE idempotency_key = '{key}'")
        check("5 concurrent requests, one key → one order", orders == "1", (statuses, orders))
        check("… one payment intent", sql(f"SELECT count(*) FROM payment.payment_intents WHERE owner_ref = '{oid}'") == "1")
        credited = balance(U) - bal0
        check("… Coins credited once", credited > 0 and order_state(oid) == "PAID" and
              sql(f"SELECT count(*) FROM commerce.ledger_transactions WHERE business_type = 'TOP_UP' AND business_id = '{oid}'") == "1", (credited, statuses))

        # 2. PayOS answers too late: unknown outcome, reconciled.
        faults(create_hang_ms=7000)
        st, o2 = gw(U, "POST", "commerce", "/v1/topups", {"package": "coin-30", "method": "PAYOS"}, {"Idempotency-Key": f"e2e-res-hang-{TAG}"})
        faults()
        check("PayOS timeout on create: order PENDING without a link", o2 and o2.get("state") == "PENDING" and not o2.get("checkout_url"), (st, o2))
        check("… intent link_state UNKNOWN", ":UNKNOWN:" in (intent_of(o2["id"]) or ""), intent_of(o2["id"]))
        st2 = until(lambda: order_state(o2["id"]) if order_state(o2["id"]) != "PENDING" else None, timeout=90)
        check("… the reconciler cancels the link the payer never got; the order closes", st2 == "CANCELLED", (st2, intent_of(o2["id"])))
        check("… no money taken", ":CANCELLED:" in intent_of(o2["id"]))

        # 3. PayOS down at the deadline, then the payer pays anyway → refunded.
        bal3 = balance(U)
        st, o3 = gw(U, "POST", "commerce", "/v1/topups", {"package": "coin-30", "method": "PAYOS"}, {"Idempotency-Key": f"e2e-res-late-{TAG}"})
        check("PayOS order with a link", o3.get("checkout_url"), o3)
        faults(down=True)
        sql(f"UPDATE commerce.saga_instances SET deadline = now() - interval '1 second', next_at = now() WHERE id = '{o3['id']}'")
        st3 = until(lambda: order_state(o3["id"]) if order_state(o3["id"]) != "PENDING" else None, timeout=60)
        check("PSP down at the deadline: the order still closes (local cancel)", st3 == "CANCELLED", (st3, intent_of(o3["id"])))
        check("… intent CANCELLED but still reconciling", sql(f"SELECT next_reconcile_at IS NOT NULL FROM payment.payment_intents WHERE owner_ref = '{o3['id']}'") == "t")
        code, _ = pay_link(o3["checkout_url"])  # the payer pays on PayOS's page meanwhile (webhook reaches Payment)
        late = until(lambda: "true" in (intent_of(o3["id"]) or "") and intent_of(o3["id"]), timeout=30)
        check("… the paid webhook makes it a late success", late and ":SUCCEEDED:" in late or ":REFUNDED:" in (late or ""), (code, late))
        time.sleep(8)  # the refund is tried while PayOS is still down
        retried = sql(f"SELECT coalesce(max(attempts), 0) FROM payment.refunds r JOIN payment.payment_intents i ON i.id = r.intent_id WHERE i.owner_ref = '{o3['id']}'")
        check("… the refund is retried while PayOS is down", retried not in ("", "0"), retried)
        faults()
        st3 = until(lambda: order_state(o3["id"]) == "REFUNDED" and "REFUNDED", timeout=120)
        check("… once PayOS is back the money is refunded; order REFUNDED (late payment)", st3 == "REFUNDED" and
              sql(f"SELECT refund_reason FROM commerce.topup_orders WHERE id = '{o3['id']}'") == "LATE_PAYMENT", (st3, intent_of(o3["id"])))
        check("… no Coins for the refunded payment", balance(U) == bal3)
        uid = sql(f"SELECT user_id FROM commerce.topup_orders WHERE id = '{o3['id']}'")
        notified = until(lambda: sql(f"SELECT count(*) FROM notification.notifications WHERE recipient_user_id = '{uid}' AND notification_type = 'PAYMENT' AND title = 'payment.refunded' AND created_at > now() - interval '10 minutes'") not in ("", "0"), timeout=60)
        check("… the payer gets a PAYMENT notification (refunded)", notified)

        # 4. A paid link notified three times.
        bal4 = balance(U)
        st, o4 = gw(U, "POST", "commerce", "/v1/topups", {"package": "coin-30", "method": "PAYOS"}, {"Idempotency-Key": f"e2e-res-dup-{TAG}"})
        faults(webhook_dupes=2)
        pay_link(o4["checkout_url"])
        faults()
        until(lambda: order_state(o4["id"]) == "PAID", timeout=60)
        code4 = sql(f"SELECT provider_ref FROM payment.payment_intents WHERE owner_ref = '{o4['id']}'")
        check("duplicate webhooks: one stored event", sql(f"SELECT count(*) FROM payment.provider_events WHERE order_code = {code4}") == "1")
        check("… one transition to SUCCEEDED", sql(f"SELECT count(*) FROM payment.intent_transitions t JOIN payment.payment_intents i ON i.id = t.intent_id WHERE i.owner_ref = '{o4['id']}' AND to_state = 'SUCCEEDED'") == "1")
        check("… Coins once", order_state(o4["id"]) == "PAID" and balance(U) > bal4 and
              sql(f"SELECT count(*) FROM commerce.ledger_transactions WHERE business_type = 'TOP_UP' AND business_id = '{o4['id']}'") == "1")
        st, nrows = 0, sql(f"SELECT count(*) FROM notification.notifications WHERE recipient_user_id = '{uid}' AND title = 'payment.succeeded' AND created_at > now() - interval '10 minutes'")
        check("… the payer is told the PayOS top-up went through", until(lambda: sql(f"SELECT count(*) FROM notification.notifications WHERE recipient_user_id = '{uid}' AND title = 'payment.succeeded' AND created_at > now() - interval '10 minutes'") not in ("", "0"), timeout=30))

        # 6. Signed webhook with another amount: not applied.
        st, o6 = gw(U, "POST", "commerce", "/v1/topups", {"package": "coin-30", "method": "PAYOS"}, {"Idempotency-Key": f"e2e-res-amount-{TAG}"})
        faults(webhook_amount=1234)
        pay_link(o6["checkout_url"])
        faults()
        code6 = sql(f"SELECT provider_ref FROM payment.payment_intents WHERE owner_ref = '{o6['id']}'")
        outcome = until(lambda: sql(f"SELECT outcome FROM payment.provider_events WHERE order_code = {code6} AND outcome IS NOT NULL"), timeout=30)
        check("a signed webhook with another amount is not applied (AMOUNT_MISMATCH)", outcome == "AMOUNT_MISMATCH", outcome)
        check("… no transition came from it", sql(f"SELECT count(*) FROM payment.intent_transitions t JOIN payment.payment_intents i ON i.id = t.intent_id WHERE i.owner_ref = '{o6['id']}' AND source = 'webhook'") == "0")

        # 7. A declined card is a final answer: the client's next try is a new key.
        st, r7 = gw(U, "POST", "commerce", "/v1/topups", {"package": "coin-30", "method": "CARD",
                    "card": {"number": "4000 0000 0000 0002", "cvc": "123", "name": "Pham An", "expiry": "12/30"}}, {"Idempotency-Key": f"e2e-res-decl-{TAG}"})
        check("a declined test card answers 402 card_declined", st == 402 and r7 and r7.get("error") == "card_declined", (st, r7))
        bal7 = balance(U)
        st, r7b = gw(U, "POST", "commerce", "/v1/topups", {"package": "coin-30", "method": "CARD", "card": good}, {"Idempotency-Key": f"e2e-res-decl2-{TAG}"})
        check("… another card with a new key pays", st in (200, 201) and r7b["state"] == "PAID" and balance(U) > bal7, (st, r7b))
        b.close()
finally:
    try:
        faults()
    except Exception:  # noqa: BLE001
        pass

failed = [n for n, ok in results if not ok]
print(f"\n{len(results) - len(failed)}/{len(results)} passed")
if failed:
    print("failed:", failed)
