"""M6 E2E: Flares on a real live broadcast. A goes live (fake camera); B claims
the daily grant and sends gifts from the tray; C (another viewer) sees the
overlay banner + effect and the chat gift line; retry/conflict semantics; the
host turns gifts off; receipts; the ledger reconciles to zero."""
import os
import re
import subprocess
import time
import uuid

from playwright.sync_api import expect, sync_playwright

exec(open(os.path.join(os.path.dirname(__file__), "e2e_glints.py"), encoding="utf-8").read().split("tmp = Path(")[0])

TAG = uuid.uuid4().hex[:6]
SHOTS = os.path.join(os.path.dirname(__file__), "glints-ui")


def sql(q):
    return subprocess.run(["docker", "exec", "glitch-postgres", "psql", "-U", "glitch", "-d", "glitch", "-tAc", q],
                          capture_output=True, text=True).stdout.strip()


with sync_playwright() as p:
    b = p.chromium.launch(headless=True, executable_path=EXE, args=[
        "--use-fake-device-for-media-stream", "--use-fake-ui-for-media-stream", "--autoplay-policy=no-user-gesture-required"])
    A = login(b, "pham.an@demo.glitch.test")
    A.context.grant_permissions(["camera", "microphone"], origin=BASE)
    SENDER, WATCHER = (os.environ["SWAP"], "vu.thu.phuong") if os.environ.get("SWAP") else ("vu.thu.phuong", "ly.kim.hanh")
    B = login(b, SENDER + "@demo.glitch.test")
    C = login(b, WATCHER + "@demo.glitch.test")

    st, mine = gw(A, "GET", "broadcast", "/v1/me/broadcasts")
    for x in (mine or {}).get("items", []):
        if x["state"] in ("DRAFT", "STARTING", "LIVE", "RECONNECTING"):
            gw(A, "POST", "broadcast", f"/v1/broadcasts/{x['id']}/end")
    st, bc = gw(A, "POST", "broadcast", "/v1/broadcasts", {"origin_type": "PERSONAL", "title": f"Flares {TAG}", "audience": "PUBLIC",
                                                            "discoverable": True, "orientation": "LANDSCAPE", "gifts_enabled": True})
    bid = bc["id"]

    # Not live yet: gifts refused.
    st, gifts = gw(B, "GET", "commerce", "/v1/gifts")
    check("catalog lists the 8 gifts with pinned effects", st == 200 and len(gifts["items"]) == 8 and all(g["effect"]["revision"] >= 1 for g in gifts["items"]), st)
    star = next(g for g in gifts["items"] if g["sku"] == "star-pop")
    st, err = gw(B, "POST", "commerce", f"/v1/broadcasts/{bid}/gifts", {"gift_id": star["id"], "quantity": 1}, {"Idempotency-Key": f"pre-{TAG}-1"})
    check("a draft broadcast takes no gifts (hidden → 404)", st == 404, (st, err))

    A.goto(BASE + f"/app/live/studio?id={bid}")
    A.get_by_role("button", name=re.compile("Join the stage|Lên sân khấu")).click()
    expect(A.get_by_role("button", name=re.compile("Go live now|Bắt đầu phát"))).to_be_enabled(timeout=30000)
    A.get_by_role("button", name=re.compile("Go live now|Bắt đầu phát")).click()
    expect(A.locator("[data-testid=live-state]")).to_have_attribute("data-state", "LIVE", timeout=120000)
    check("host is live", True)

    # Wallet: simulated, daily grant once.
    st, w0 = gw(B, "GET", "commerce", "/v1/wallet")
    check("wallet says simulated credits", st == 200 and w0["simulated"] is True and w0["unit"] == "FLARE_CREDIT", st)
    B.goto(BASE + f"/app/live/{bid}")
    tray = B.locator("[data-testid=gift-tray]")
    B.locator("[data-testid=gift-toggle]").click(timeout=60000)
    expect(tray).to_be_visible(timeout=30000)
    expect(B.locator("[data-testid=flares-balance]")).to_contain_text(re.compile(r"\d"), timeout=15000)
    claim = tray.get_by_role("button", name=re.compile("Claim|Nhận"))
    if claim.count():
        claim.click()
        expect(B.get_by_text(re.compile(r"\+\d+ Flares"))).to_be_visible(timeout=10000)
        check("daily grant claimed from the tray", True)
    st, w1 = gw(B, "GET", "commerce", "/v1/wallet")
    st2, g2 = gw(B, "POST", "commerce", "/v1/wallet/daily-grant")
    st3, w2 = gw(B, "GET", "commerce", "/v1/wallet")
    check("daily grant once per day", w1["claimed_today"] and st2 == 200 and g2["granted"] == 0 and w2["balance"] == w1["balance"], (w1, g2))
    start = w1["balance"]

    # C watches; B sends 5× Star Pop from the tray.
    C.goto(BASE + f"/app/live/{bid}")
    expect(C.locator("[data-testid=live-chat-lines]")).to_be_visible(timeout=30000)
    B.wait_for_function("() => { const v = document.querySelector('[data-testid=live-video]'); return v && v.readyState >= 2; }", timeout=60000)
    C.wait_for_timeout(1500)
    tray.get_by_role("radio", name=re.compile("Star Pop|Sao bừng")).click()
    tray.get_by_role("radio", name="×5").click()
    tray.locator("[data-testid=gift-send]").click()
    try:
        expect(B.get_by_text(re.compile("You sent 5× Star Pop|Bạn đã gửi 5× Sao bừng"))).to_be_visible(timeout=10000)
        check("sender gets a receipt toast", True)
    except Exception:  # noqa: BLE001
        check("sender gets a receipt toast", False)
    try:
        expect(C.locator("[data-testid=gift-banner]").first).to_contain_text(re.compile("5× (Star Pop|Sao bừng)"), timeout=10000)
        check("another viewer sees the gift banner over the player", True)
    except Exception:  # noqa: BLE001
        check("another viewer sees the gift banner over the player", False)
    try:
        expect(C.locator("[data-testid=gift-effect]").first).to_be_visible(timeout=5000)
        check("the pinned Cosmetics effect plays", True)
    except Exception:  # noqa: BLE001
        check("the pinned Cosmetics effect plays", False)
    C.screenshot(path=os.path.join(SHOTS, "live-gift-overlay.png"))
    try:
        expect(A.locator("[data-testid=chat-gift]").first).to_be_visible(timeout=10000)
        check("host sees the gift line in chat", True)
    except Exception:  # noqa: BLE001
        check("host sees the gift line in chat", False)
    st, w3 = gw(B, "GET", "commerce", "/v1/wallet")
    check("balance went down by 5 × 10", w3["balance"] == start - 50, (start, w3["balance"]))
    B.screenshot(path=os.path.join(SHOTS, "live-gift-tray.png"))

    # Idempotency over the API.
    key = f"e2e-{TAG}-retry"
    s1, r1 = gw(B, "POST", "commerce", f"/v1/broadcasts/{bid}/gifts", {"gift_id": star["id"], "quantity": 1}, {"Idempotency-Key": key})
    s2, r2 = gw(B, "POST", "commerce", f"/v1/broadcasts/{bid}/gifts", {"gift_id": star["id"], "quantity": 1}, {"Idempotency-Key": key})
    check("retry with the same key returns the same receipt", s1 == 201 and s2 == 200 and r1["id"] == r2["id"], (s1, s2))
    s3, e3 = gw(B, "POST", "commerce", f"/v1/broadcasts/{bid}/gifts", {"gift_id": star["id"], "quantity": 2}, {"Idempotency-Key": key})
    check("same key, different request → 409", s3 == 409 and e3.get("error") == "idempotency_conflict", s3)
    s4, _ = gw(B, "POST", "commerce", f"/v1/broadcasts/{bid}/gifts", {"gift_id": star["id"], "quantity": 1})
    check("a send needs an Idempotency-Key", s4 == 428, s4)
    st, w4 = gw(B, "GET", "commerce", "/v1/wallet")
    check("the retry charged once", w4["balance"] == start - 60, w4["balance"])
    phoenix = next(g for g in gifts["items"] if g["sku"] == "phoenix")
    s5, e5 = gw(B, "POST", "commerce", f"/v1/broadcasts/{bid}/gifts", {"gift_id": phoenix["id"], "quantity": 99}, {"Idempotency-Key": f"e2e-{TAG}-big"})
    check("overspend refused", s5 == 409 and e5.get("error") == "insufficient_credits", s5)
    s6, e6 = gw(A, "POST", "commerce", f"/v1/broadcasts/{bid}/gifts", {"gift_id": star["id"], "quantity": 1}, {"Idempotency-Key": f"e2e-{TAG}-self"})
    check("the host cannot gift themself", s6 == 400, s6)

    # Receipts.
    st, rc = gw(B, "GET", "commerce", "/v1/me/gift-receipts?limit=5")
    check("receipts list the sends, newest first", st == 200 and rc["items"][0]["id"] == r1["id"] and rc["items"][0]["broadcast_id"] == bid, st)
    st, rcC = gw(C, "GET", "commerce", "/v1/me/gift-receipts?limit=50")
    check("receipts are private", st == 200 and all(x["id"] != r1["id"] for x in rcC["items"]), st)

    # Host turns Flares off → sends refused, the tray says so.
    A.get_by_role("switch", name=re.compile("Allow Flares|Cho phép Flares")).click()
    A.wait_for_timeout(800)
    s7, e7 = gw(B, "POST", "commerce", f"/v1/broadcasts/{bid}/gifts", {"gift_id": star["id"], "quantity": 1}, {"Idempotency-Key": f"e2e-{TAG}-off"})
    check("gifts off → refused", s7 == 409 and e7.get("error") == "gifts_disabled", s7)
    B.reload()
    try:
        expect(B.locator("[data-testid=live-video]")).to_be_visible(timeout=30000)
        expect(B.locator("[data-testid=gift-toggle]")).to_have_count(0, timeout=20000)
        check("the gift button is gone when gifts are off", True)
    except Exception:  # noqa: BLE001
        check("the gift button is gone when gifts are off", False)

    gw(A, "POST", "broadcast", f"/v1/broadcasts/{bid}/end")
    s8, e8 = gw(B, "POST", "commerce", f"/v1/broadcasts/{bid}/gifts", {"gift_id": star["id"], "quantity": 1}, {"Idempotency-Key": key})
    check("a retry after the end still returns its receipt", s8 == 200 and e8["id"] == r1["id"], s8)

    # Ledger health (read-only SQL against local Postgres).
    time.sleep(1)
    drift = sql("""SELECT count(*) FROM commerce.wallet_accounts a LEFT JOIN (SELECT account_id, sum(delta_units) t
                   FROM commerce.ledger_entries GROUP BY account_id) e ON e.account_id = a.id
                   WHERE a.owner_type = 'USER' AND a.balance_cache <> coalesce(e.t, 0)""")
    total = sql("SELECT coalesce(sum(delta_units), 0) FROM commerce.ledger_entries")
    pending = sql("SELECT count(*) FROM commerce.outbox_events WHERE published_at IS NULL")
    check("ledger reconciles: no drift, entries sum to 0, outbox drained", drift == "0" and total == "0" and pending == "0", (drift, total, pending))
    b.close()

failed = [n for n, ok in results if not ok]
print(f"\n{len(results) - len(failed)}/{len(results)} passed")
if failed:
    print("failed:", failed)
