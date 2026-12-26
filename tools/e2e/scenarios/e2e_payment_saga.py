"""E2E Payment Service + top-up saga (GL-ADR-053/054) on the real stack.

Card: an expired card is refused (the order closes FAILED, no Coins); a good
card is charged by Payment and the saga credits the Coins in the same
request (intent SUCCEEDED, saga COMPLETED, Payment's event delivered to
Commerce). PayOS: the UI opens the mock checkout, the buyer pays, comes back
and the order is PAID once; a second PayOS order is abandoned and the
cancelled link closes the order through the saga's compensation. Account
state independent (expected Coins come from the offer). Test data stays:
top-up orders are part of the ledger (append-only).

  uv run --no-project --with playwright python tools/e2e/scenarios/e2e_payment_saga.py
"""
import os
import re
import time

from playwright.sync_api import expect, sync_playwright

exec(open(os.path.join(os.path.dirname(__file__), "e2e_live_phase1.py"), encoding="utf-8").read().split("with sync_playwright() as p:")[0])
SHOTS = os.path.join(os.path.dirname(__file__), "out", "payment-saga")
os.makedirs(SHOTS, exist_ok=True)


def balance(pg):
    st, w = gw(pg, "GET", "commerce", "/v1/wallet")
    return w["balance"]


def expected(pg, code):
    st, off = gw(pg, "GET", "commerce", "/v1/topups/offer")
    pkg = next(p for p in off["packages"] if p["code"] == code)
    bonus = pkg["coins"] * off.get("first_bonus_percent", 0) // 100 if off.get("first") else 0
    return pkg["coins"] + bonus


def until(fn, timeout=20):
    end = time.time() + timeout
    while time.time() < end:
        v = fn()
        if v:
            return v
        time.sleep(0.5)
    return fn()


with sync_playwright() as p:
    b = p.chromium.launch(headless=True, executable_path=EXE)
    U = login(b, "pham.an@demo.glitch.test")
    U.set_viewport_size({"width": 1400, "height": 950})

    # 1. Card: expired refused → order FAILED, no Coins.
    bal0 = balance(U)
    st, r = gw(U, "POST", "commerce", "/v1/topups", {"package": "coin-70", "method": "CARD",
               "card": {"number": "4242424242424242", "cvc": "123", "name": "Pham An", "expiry": "11/25"}}, {"Idempotency-Key": f"e2e-pay-exp-{TAG}"})
    check("an expired card is refused (422 card_expired)", st == 422 and r and r.get("error") == "card_expired", (st, r))
    check("refused card: no Coins", balance(U) == bal0)
    check("refused card: its order closed FAILED", sql(f"SELECT state FROM commerce.topup_orders WHERE idempotency_key = 'e2e-pay-exp-{TAG}'") == "FAILED")

    # 2. Card: charged by Payment, credited by the saga in the same request.
    want = expected(U, "coin-70")
    st, o = gw(U, "POST", "commerce", "/v1/topups", {"package": "coin-70", "method": "CARD",
               "card": {"number": "4242 4242 4242 4242", "cvc": "123", "name": "Pham An", "expiry": "12/30"}}, {"Idempotency-Key": f"e2e-pay-card-{TAG}"})
    check("card top-up PAID at once", st in (200, 201) and o["state"] == "PAID", (st, o))
    check("Coins credited once", balance(U) == bal0 + want, (bal0, want, balance(U)))
    oid = o["id"]
    check("saga COMPLETED: attach, await, credit", sql(f"SELECT state || ':' || (SELECT count(*) FROM commerce.saga_steps s WHERE s.saga_id = i.id AND outcome = 'OK') FROM commerce.saga_instances i WHERE id = '{oid}'") == "COMPLETED:3")
    check("Payment intent SUCCEEDED, card kept as brand + last 4 only", sql(f"SELECT state || ':' || card_brand || ':' || card_last4 FROM payment.payment_intents WHERE owner = 'commerce' AND owner_ref = '{oid}'") == "SUCCEEDED:VISA:4242")
    check("Payment's event reached Commerce", until(lambda: sql(f"SELECT published_at IS NOT NULL FROM payment.outbox_events e JOIN payment.payment_intents i ON i.id = e.aggregate_id WHERE i.owner_ref = '{oid}'") == "t"))
    st, again = gw(U, "POST", "commerce", "/v1/topups", {"package": "coin-70", "method": "CARD",
                   "card": {"number": "4242 4242 4242 4242", "cvc": "123", "name": "Pham An", "expiry": "12/30"}}, {"Idempotency-Key": f"e2e-pay-card-{TAG}"})
    check("retry with the same key: same order, no second charge", again["id"] == oid and balance(U) == bal0 + want and
          sql(f"SELECT count(*) FROM payment.payment_intents WHERE owner_ref = '{oid}'") == "1")

    # 3. PayOS through the UI: checkout, pay, back — PAID once.
    bal1 = balance(U)
    want = expected(U, "coin-70")
    U.goto(BASE + "/app/live")
    st, live = gw(U, "GET", "broadcast", "/v1/broadcasts/live")
    U.goto(BASE + "/app/shop")
    st, created = gw(U, "POST", "commerce", "/v1/topups", {"package": "coin-70", "method": "PAYOS"}, {"Idempotency-Key": f"e2e-pay-payos-{TAG}"})
    check("PayOS order PENDING with a checkout link", created["state"] == "PENDING" and created.get("checkout_url"), created)
    check("saga WAITING for the payment", sql(f"SELECT state FROM commerce.saga_instances WHERE id = '{created['id']}'") == "WAITING")
    U.goto(created["checkout_url"])
    U.get_by_role("button", name=re.compile("thành công")).click()
    U.wait_for_url(re.compile(r"/app/wallet/topup/return"), timeout=15000)
    expect(U.locator("[data-testid=topup-return]:visible").first).to_have_attribute("data-state", "PAID", timeout=20000)
    U.screenshot(path=os.path.join(SHOTS, "payos-return.png"))
    check("PayOS credited once", balance(U) == bal1 + want, (bal1, want, balance(U)))
    check("PayOS saga COMPLETED", sql(f"SELECT state FROM commerce.saga_instances WHERE id = '{created['id']}'") == "COMPLETED")

    # 4. PayOS abandoned: the buyer cancels on the checkout page → compensation closes the order.
    st, c = gw(U, "POST", "commerce", "/v1/topups", {"package": "coin-30", "method": "PAYOS"}, {"Idempotency-Key": f"e2e-pay-cancel-{TAG}"})
    U.goto(c["checkout_url"])
    cancel = U.get_by_role("button", name=re.compile("Huỷ|Hủy|Cancel"))
    if cancel.count():
        cancel.first.click()
        U.wait_for_timeout(1500)
    st, cc = gw(U, "POST", "commerce", f"/v1/topups/{c['id']}/confirm")
    final = until(lambda: sql(f"SELECT state FROM commerce.topup_orders WHERE id = '{c['id']}'") in ("CANCELLED", "EXPIRED") and
                  sql(f"SELECT state FROM commerce.topup_orders WHERE id = '{c['id']}'"))
    check("an abandoned PayOS order is closed by compensation (no Coins)", final in ("CANCELLED", "EXPIRED") and balance(U) == bal1 + want, (final, cc))
    check("its saga COMPENSATED", sql(f"SELECT state FROM commerce.saga_instances WHERE id = '{c['id']}'") == "COMPENSATED")
    b.close()

failed = [n for n, ok in results if not ok]
print(f"\n{len(results) - len(failed)}/{len(results)} passed")
if failed:
    print("failed:", failed)
