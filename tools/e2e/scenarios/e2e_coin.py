"""E2E: Coin top-ups, the new gift tray, vertical-only gifts, the designed
LEGENDARY banner and the quiet Glint Flow bar.

H hosts (adolf.textor). V (nguyen.my.tam) tops up by card for the first
time (bonus + one free welcome gift), sends the free gift and a paid one
(the tray closes after each), then a LEGENDARY test gift whose banner the
designer D (ly.kim.hanh) laid out. W (le.bao.khoi) tops up through PayOS
(local mock). Test broadcasts and the test gift are removed afterwards; the
append-only ledger keeps the demo top-ups and sends (by design)."""
import os
import re
import subprocess
import time
import uuid

from playwright.sync_api import expect, sync_playwright

exec(open(os.path.join(os.path.dirname(__file__), "e2e_glints.py"), encoding="utf-8").read().split("tmp = Path(")[0])
SHOTS = os.path.join(os.path.dirname(__file__), "glints-ui")
os.makedirs(SHOTS, exist_ok=True)
TAG = uuid.uuid4().hex[:5]
WELCOME = "dz-7358734a37"  # Khỉ Nhà Giàu
PSQL = ["docker", "exec", "glitch-postgres", "psql", "-U", "glitch", "-d", "glitch", "-tAc"]


def sql(q):
    return subprocess.run(PSQL + [q], capture_output=True, text=True).stdout.strip()


def go_live(pg, title, orientation="PORTRAIT"):
    st, mine = gw(pg, "GET", "broadcast", "/v1/me/broadcasts")
    for x in (mine or {}).get("items", []):
        if x["state"] in ("DRAFT", "STARTING", "LIVE", "RECONNECTING"):
            gw(pg, "POST", "broadcast", f"/v1/broadcasts/{x['id']}/end")
    st, bc = gw(pg, "POST", "broadcast", "/v1/broadcasts", {"origin_type": "PERSONAL", "title": title, "audience": "PUBLIC",
                                                             "discoverable": True, "orientation": orientation, "gifts_enabled": True})
    pg.goto(BASE + f"/app/live/studio?id={bc['id']}")
    pg.get_by_role("button", name=re.compile("Join the stage|Lên sân khấu")).click()
    expect(pg.get_by_role("button", name=re.compile("Go live now|Bắt đầu phát"))).to_be_enabled(timeout=60000)
    pg.get_by_role("button", name=re.compile("Go live now|Bắt đầu phát")).click()
    expect(pg.locator("[data-testid=live-state]")).to_have_attribute("data-state", "LIVE", timeout=120000)
    return bc["id"]


def balance(pg):
    st, w = gw(pg, "GET", "commerce", "/v1/wallet")
    return w["balance"], w.get("vouchers") or []


test_gift = None
with sync_playwright() as p:
    b = p.chromium.launch(headless=True, executable_path=EXE, args=[
        "--use-fake-device-for-media-stream", "--use-fake-ui-for-media-stream", "--autoplay-policy=no-user-gesture-required"])
    H = login(b, "adolf.textor@demo.glitch.test")
    H.context.grant_permissions(["camera", "microphone"], origin=BASE)
    V = login(b, os.environ.get("VIEWER", "nguyen.my.tam@demo.glitch.test"))
    W = login(b, os.environ.get("PAYER", "le.bao.khoi@demo.glitch.test"))
    D = login(b, "ly.kim.hanh@demo.glitch.test")

    # 1. Landscape lives never take gifts.
    st, land = gw(H, "POST", "broadcast", "/v1/broadcasts", {"origin_type": "PERSONAL", "title": f"E2E coin ngang {TAG}", "audience": "PUBLIC",
                                                              "discoverable": False, "orientation": "LANDSCAPE", "gifts_enabled": True})
    check("a landscape live starts without gifts", st == 201 and land["gifts_enabled"] is False, (st, land.get("gifts_enabled")))
    st, _ = gw(H, "POST", "broadcast", f"/v1/broadcasts/{land['id']}/moderation", {"action": "ENABLE_GIFTS"})
    check("gifts cannot be switched on for a landscape live", st == 400, st)
    gw(H, "POST", "broadcast", f"/v1/broadcasts/{land['id']}/end")
    H.goto(BASE + "/app/live/studio")
    H.select_option("#live-orientation", "LANDSCAPE")
    check("the studio says gifts are for vertical lives", H.locator("[data-testid=gifts-portrait-only]").is_visible())
    H.select_option("#live-orientation", "PORTRAIT")
    check("a vertical live offers the gift switch", H.get_by_text(re.compile("Allow gifts|Cho phép tặng quà")).count() >= 1)

    # 2. The designer lays out a LEGENDARY test gift's banner.
    st, g = gw(D, "POST", "cosmetics", "/v1/designer/gift-effects", {"rarity": "LEGENDARY", "name": {"en": f"E2E Crown {TAG}", "vi": f"E2E Vương miện {TAG}"},
                                                                     "render": {"asset": "pvfx/holy/halo-crown"}, "price": 1, "tier": "MEDIUM"})
    check("test LEGENDARY gift drafted", st in (200, 201), st)
    test_gift = g["slug"]
    st, _ = gw(D, "POST", "cosmetics", "/v1/designer/gift-effects", {"rarity": "EPIC", "name": {"en": "x", "vi": "y"}, "price": 1, "tier": "SMALL",
                                                                     "render": {"asset": "pvfx/holy/halo-crown", "banner": {"box": [0, 0, 1, 0.1], "text": [0.1, 0.1, 0.8, 0.8]}}})
    check("a banner on a non-LEGENDARY gift is refused", st == 400, st)
    D.set_viewport_size({"width": 1500, "height": 1000})
    D.goto(BASE + "/app/designer")
    D.get_by_role("tab", name=re.compile("Live gifts|Quà Live")).click()
    D.locator("[data-testid=designer-gift-list] button").filter(has_text=f"{TAG}").first.click()
    bd = D.locator("[data-testid=banner-designer]")
    expect(bd).to_be_visible(timeout=10000)
    D.locator("[data-testid=banner-stage]").scroll_into_view_if_needed()
    D.wait_for_timeout(500)
    box = D.locator("[data-testid=banner-box]")
    before = box.bounding_box()
    # Move the banner down a little, then stretch it from its bottom-right corner.
    D.mouse.move(before["x"] + before["width"] * 0.08, before["y"] + before["height"] * 0.5)
    D.mouse.down()
    D.mouse.move(before["x"] + before["width"] * 0.08, before["y"] + before["height"] * 0.5 + 40, steps=8)
    D.mouse.up()
    se = box.locator("> [data-corner=se]")
    s = se.bounding_box()
    D.mouse.move(s["x"] + s["width"] / 2, s["y"] + s["height"] / 2)
    D.mouse.down()
    D.mouse.move(s["x"] + s["width"] / 2 - 10, s["y"] + s["height"] / 2 + 25, steps=8)
    D.mouse.up()
    after = box.bounding_box()
    check("the banner moves and stretches on the stage", after["y"] > before["y"] + 20 and after["height"] > before["height"] + 10,
          (round(before["y"]), round(after["y"]), round(before["height"]), round(after["height"])))
    tb = D.locator("[data-testid=banner-text]")
    t0 = tb.bounding_box()
    c = tb.locator("[data-corner=nw]").bounding_box()
    D.mouse.move(c["x"] + c["width"] / 2, c["y"] + c["height"] / 2)
    D.mouse.down()
    D.mouse.move(c["x"] + c["width"] / 2 + 15, c["y"] + c["height"] / 2 + 4, steps=6)
    D.mouse.up()
    t1 = tb.bounding_box()
    check("the text area resizes from a corner", t1["width"] < t0["width"] - 8, (round(t0["width"]), round(t1["width"])))
    D.locator("[data-testid=banner-font]").fill("130")
    D.screenshot(path=os.path.join(SHOTS, "designer-banner.png"))
    D.get_by_role("button", name=re.compile("Save gift|Lưu quà")).click()
    D.wait_for_timeout(1500)
    st, mine = gw(D, "GET", "cosmetics", "/v1/designer/gift-effects")
    saved = next(x for x in mine["items"] if x["slug"] == test_gift)
    ban = saved["render"].get("banner")
    check("the banner layout is saved with the gift", bool(ban) and ban["box"][1] > 0.03 and abs(ban.get("font", 1) - 1.3) < 0.01, ban)
    D.get_by_role("button", name=re.compile("^(Publish to Live|Phát hành lên Live)$")).click()
    D.wait_for_timeout(1000)

    # 3. A vertical live; the viewer's page looks like a phone live.
    room = go_live(H, f"E2E coin live {TAG}")
    V.set_viewport_size({"width": 1600, "height": 950})
    V.goto(BASE + f"/app/live/{room}")
    V.wait_for_function("() => { const v = document.querySelector('[data-testid=live-video]'); return v && v.readyState >= 2; }", timeout=60000)
    check("suggested lives beside the player", V.locator("[data-testid=live-suggested]").is_visible())
    check("host chip with Follow on the player", V.locator("[data-testid=live-host-chip]").is_visible())
    V.screenshot(path=os.path.join(SHOTS, "live-watch-layout.png"))

    # 4. The tray: hovering a gift plays it in its tile, never bigger.
    bal0, v0 = balance(V)
    V.locator("[data-testid=gift-toggle]").click()
    tray = V.locator("[data-testid=gift-tray]")
    expect(tray).to_be_visible(timeout=10000)
    tile = V.locator("[data-testid=gift-tile]").nth(2)
    expect(tile).to_be_visible(timeout=10000)
    V.wait_for_timeout(1200)
    tb0 = tile.bounding_box()
    tile.hover()
    V.wait_for_timeout(900)
    tb1 = tile.bounding_box()
    check("a hovered gift plays inside its tile, same size", abs(tb0["width"] - tb1["width"]) < 1 and abs(tb0["height"] - tb1["height"]) < 1)
    V.screenshot(path=os.path.join(SHOTS, "gift-tray-hover.png"))

    # 5. First top-up by card: bonus and the free welcome gift.
    V.locator("[data-testid=topup-open]").click()
    dlg = V.locator("[data-testid=topup-dialog]")
    expect(dlg).to_be_visible(timeout=10000)
    expect(V.locator("[data-testid=topup-first-offer]")).to_be_visible(timeout=10000)
    check("first top-up offer names the free gift", "Khỉ Nhà Giàu" in dlg.inner_text() or "Lion Trump" in dlg.inner_text())
    V.locator("[data-testid=topup-package][data-code=coin-1400]").click()
    check("1400 shows +280 bonus", "+280" in V.locator("[data-testid=topup-package][data-code=coin-1400]").inner_text())
    V.fill("#card-number", "4242424242424242")
    V.fill("#card-name", "Nguyen My Tam")
    V.fill("#card-expiry", "1125")
    V.fill("#card-cvc", "123")
    check("expiry is typed as MM/YY", V.input_value("#card-expiry") == "11/25", V.input_value("#card-expiry"))
    V.locator("[data-testid=topup-pay]").click()
    check("an expired card is caught", V.get_by_role("alert").count() >= 1)
    V.fill("#card-expiry", "1226")
    V.screenshot(path=os.path.join(SHOTS, "topup-dialog.png"))
    V.locator("[data-testid=topup-pay]").click()
    expect(dlg).to_be_hidden(timeout=15000)
    bal1, v1 = balance(V)
    check("card top-up credits 1400 + 280 at once", bal1 == bal0 + 1680, (bal0, bal1))
    check("one free welcome gift", any(x["gift_sku"] == WELCOME and x["uses_left"] == 1 for x in v1), v1)
    full = sql("SELECT count(*) FROM commerce.topup_orders WHERE card_last4 IS NOT NULL AND (card_last4 !~ '^[0-9]{4}$')")
    check("only the last four digits are stored", full == "0")

    # 6. Free send of the welcome gift closes the tray; the wallet is untouched.
    free_tile = V.locator(f"[data-testid=gift-tile][data-sku={WELCOME}]")
    expect(free_tile).to_contain_text(re.compile("Free"), timeout=10000)
    free_tile.click()
    expect(free_tile).to_have_attribute("aria-checked", "true", timeout=3000)
    V.wait_for_timeout(800)
    V.screenshot(path=os.path.join(SHOTS, "gift-free-selected.png"))
    V.locator("[data-testid=gift-send]").click()
    expect(tray).to_be_hidden(timeout=10000)
    bal2, v2 = balance(V)
    check("the free send leaves the wallet untouched and is used up", bal2 == bal1 and not any(x["gift_sku"] == WELCOME for x in v2), (bal1, bal2, v2))

    # 7. A paid send closes the tray too.
    V.locator("[data-testid=gift-toggle]").click()
    expect(tray).to_be_visible(timeout=10000)
    cheap = V.locator("[data-testid=gift-tile][data-sku=spark-heart]")
    cheap.click()
    V.locator("[data-testid=gift-send]").click()
    expect(tray).to_be_hidden(timeout=10000)
    bal3, _ = balance(V)
    check("a paid send charges the price", bal3 == bal2 - 5, (bal2, bal3))

    # 8. LEGENDARY: the designed banner, text centred.
    deadline = time.time() + 75
    gift = None
    while time.time() < deadline and gift is None:
        st, gifts = gw(V, "GET", "commerce", "/v1/gifts")
        gift = next((x for x in gifts["items"] if x["sku"] == test_gift), None)
        if gift is None:
            V.wait_for_timeout(5000)
    check("the published test gift is offered", gift is not None)
    if gift:
        st, rc = gw(V, "POST", "commerce", f"/v1/broadcasts/{room}/gifts", {"gift_id": gift["id"], "quantity": 1}, {"Idempotency-Key": f"coin-legend-{TAG}"})
        banner = V.locator("[data-testid=legendary-banner]")
        expect(banner).to_be_visible(timeout=10000)
        V.wait_for_timeout(1500)
        fb = V.locator("[data-testid=live-frame]").bounding_box()
        bb = banner.bounding_box()
        check("the banner sits where the designer put it", abs((bb["y"] - fb["y"]) / fb["height"] - ban["box"][1]) < 0.02,
              (round((bb["y"] - fb["y"]) / fb["height"], 3), ban["box"][1]))
        line = V.locator("[data-testid=legendary-text]").bounding_box()
        area_top = bb["y"] + ban["text"][1] * bb["height"]
        area_mid = area_top + ban["text"][3] * bb["height"] / 2
        check("the running line is vertically centred in its area", abs((line["y"] + line["height"] / 2) - area_mid) < 3,
              (round(line["y"] + line["height"] / 2), round(area_mid)))
        weight = V.evaluate("() => getComputedStyle(document.querySelector('[data-testid=legendary-text] .legendary-name')).fontWeight")
        gweight = V.evaluate("() => getComputedStyle(document.querySelector('[data-testid=legendary-text] .legendary-gift')).fontWeight")
        check("the sender is not bold; the gift is lightly bold", int(weight) <= 500 and 500 < int(gweight) <= 600, (weight, gweight))
        V.screenshot(path=os.path.join(SHOTS, "legendary-designed.png"))

    # 9. PayOS through the local mock.
    W.goto(BASE + f"/app/live/{room}")
    bw0, _ = balance(W)
    W.locator("[data-testid=gift-toggle]").click()
    W.locator("[data-testid=topup-open]").click()
    expect(W.locator("[data-testid=topup-dialog]")).to_be_visible(timeout=10000)
    W.locator("[data-testid=topup-package][data-code=coin-70]").click()
    W.locator("[data-testid=topup-method-PAYOS]").click()
    W.locator("[data-testid=topup-pay]").click()
    W.wait_for_url(re.compile(r"127\.0\.0\.1:8099/checkout/"), timeout=15000)
    check("PayOS checkout opens", True)
    W.get_by_role("button", name=re.compile("thành công")).click()
    W.wait_for_url(re.compile(r"/app/wallet/topup/return"), timeout=15000)
    expect(W.locator("[data-testid=topup-return]")).to_have_attribute("data-state", "PAID", timeout=20000)
    bw1, _ = balance(W)
    check("PayOS top-up credited once after PayOS says paid", bw1 == bw0 + 70 + 14, (bw0, bw1))
    W.screenshot(path=os.path.join(SHOTS, "topup-return.png"))
    W.get_by_role("link", name=re.compile("Back to the live|Quay lại phiên live")).click()
    W.wait_for_url(re.compile(rf"/app/live/{room}"), timeout=15000)
    check("back to the live", True)

    # 10. Glint Flow: a quiet centred bar, no mute button.
    V.goto(BASE + "/app/glints")
    expect(V.locator("[data-testid=flow-tabs]").first).to_be_attached(timeout=20000)
    V.wait_for_timeout(1500)
    vis = V.locator("[data-testid=flow-tabs]:visible")
    check("one tab bar on screen", vis.count() == 1, (V.locator("[data-testid=flow-tabs]").count(), vis.count()))
    fb = vis.first.bounding_box()
    vw = V.viewport_size["width"]
    check("tabs are centred", abs((fb["x"] + fb["width"] / 2) - (72 + (vw - 72) / 2)) < 40, round(fb["x"] + fb["width"] / 2))
    check("no mute button and a small +", V.get_by_role("button", name=re.compile("Unmute|Bật tiếng|Mute|Tắt tiếng")).count() == 0
          and V.locator("[data-testid=composer-plus]").is_visible())
    V.screenshot(path=os.path.join(SHOTS, "glint-flow-bar.png"), clip=dict(x=0, y=0, width=1600, height=200))

    gw(H, "POST", "broadcast", f"/v1/broadcasts/{room}/end")
    b.close()

# Clean up: test broadcasts and the test gift (ledger rows stay: append-only).
out = subprocess.run(["uv", "run", "--no-project", "python", os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "..", "load", "cleanup.py"), "E2E coin"], capture_output=True, text=True)
left = sql("SELECT count(*) FROM broadcast.broadcasts WHERE title LIKE 'E2E coin%'")
check("test broadcasts deleted", left == "0", (out.stdout.strip()[-200:], left))
if test_gift:
    sql(f"UPDATE cosmetics.items SET status = 'RETIRED', updated_at = now(), version = version + 1 WHERE slug = '{test_gift}'")
    sql(f"UPDATE commerce.gift_definitions SET state = 'RETIRED', updated_at = now(), version = version + 1 WHERE sku = '{test_gift}'")
    check("test gift retired", sql(f"SELECT status FROM cosmetics.items WHERE slug = '{test_gift}'") == "RETIRED")

failed = [n for n, ok in results if not ok]
print(f"\n{len(results) - len(failed)}/{len(results)} passed")
if failed:
    print("failed:", failed)
