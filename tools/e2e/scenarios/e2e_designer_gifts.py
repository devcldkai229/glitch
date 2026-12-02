"""M6b E2E: a designer makes a Live gift effect in Designer Studio, prices it in
Flares and publishes it; Commerce offers it; a viewer sends it on a real live
broadcast and another viewer sees the effect; a price change and a retire
follow through; non-designers are refused."""
import os
import re
import time
import uuid

from playwright.sync_api import expect, sync_playwright

exec(open(os.path.join(os.path.dirname(__file__), "e2e_glints.py"), encoding="utf-8").read().split("tmp = Path(")[0])

TAG = uuid.uuid4().hex[:5]
SHOTS = os.path.join(os.path.dirname(__file__), "glints-ui")
NAME_EN, NAME_VI = f"Comet {TAG}", f"Sao chổi {TAG}"


def wait_gift(pg, pred, timeout=150):
    t0 = time.time()
    while time.time() - t0 < timeout:
        st, gifts = gw(pg, "GET", "commerce", "/v1/gifts")
        if st == 200:
            hit = [g for g in gifts["items"] if pred(g)]
            if hit:
                return hit[0], time.time() - t0
        time.sleep(3)
    return None, time.time() - t0


with sync_playwright() as p:
    b = p.chromium.launch(headless=True, executable_path=EXE, args=[
        "--use-fake-device-for-media-stream", "--use-fake-ui-for-media-stream", "--autoplay-policy=no-user-gesture-required"])
    D = login(b, "ly.kim.hanh@demo.glitch.test")       # designer, later a viewer
    A = login(b, "pham.an@demo.glitch.test")           # host, not a designer
    A.context.grant_permissions(["camera", "microphone"], origin=BASE)
    S = login(b, "dang.bao.tien@demo.glitch.test")     # sender

    st, _ = gw(A, "POST", "cosmetics", "/v1/designer/gift-effects", {"rarity": "RARE", "name": {"en": "x", "vi": "y"},
                                                                     "render": {"asset": "pvfx/ui/heart-pickup"}, "price": 5, "tier": "SMALL"})
    check("a non-designer cannot create gift effects", st == 403, st)
    st, _ = gw(D, "POST", "cosmetics", "/v1/designer/gift-effects", {"rarity": "RARE", "name": {"en": "x", "vi": "y"},
                                                                     "render": {"asset": "pvfx/ui/heart-pickup"}, "price": 0, "tier": "SMALL"})
    check("a zero price is refused", st == 400, st)

    # Designer Studio → Live gifts tab.
    D.goto(BASE + "/app/designer")
    D.get_by_role("tab", name=re.compile("Live gifts|Quà Live")).click()
    D.get_by_role("button", name=re.compile("Choose an asset to start|Chọn")).first.click()
    dlg = D.get_by_role("dialog")
    expect(dlg).to_be_visible(timeout=10000)
    dlg.get_by_role("radio").nth(1).click()
    dlg.get_by_role("textbox").first.fill("firework")
    dlg.get_by_role("button").filter(has_text=re.compile("firework", re.I)).first.click()
    if dlg.is_visible():
        D.keyboard.press("Escape")
    D.fill("#gift-name-en", NAME_EN)
    D.fill("#gift-name-vi", NAME_VI)
    D.fill("#gift-price", "15")
    D.select_option("#gift-tier", "LARGE")
    D.get_by_role("button", name=re.compile("Save gift|Lưu quà")).click()
    expect(D.get_by_role("button", name=re.compile("^(Publish to Live|Phát hành lên Live)$"))).to_be_visible(timeout=10000)
    st, mine = gw(D, "GET", "cosmetics", "/v1/designer/gift-effects")
    g = next((x for x in mine["items"] if x["name"]["en"] == NAME_EN), None)
    check("draft saved with its Flares price and tier", g is not None and g["status"] == "DRAFT" and g["price"] == 15 and g["tier"] == "LARGE", g)
    expect(D.locator("[data-testid=gift-stage]")).to_be_visible()
    D.screenshot(path=os.path.join(SHOTS, "designer-gift-editor.png"))
    st, gifts = gw(S, "GET", "commerce", "/v1/gifts")
    check("a draft is not offered", all(x["sku"] != g["slug"] for x in gifts["items"]))
    D.get_by_role("button", name=re.compile("^(Publish to Live|Phát hành lên Live)$")).click()
    expect(D.get_by_role("button", name=re.compile("^(Stop offering|Ngừng bán)$"))).to_be_visible(timeout=10000)
    check("published from the studio", True)

    offered, waited = wait_gift(S, lambda x: x["sku"] == g["slug"])
    check("Commerce offers the designer gift at the designer's price", offered is not None and offered["price"] == 15 and offered["tier"] == "LARGE"
          and offered["name"]["vi"] == NAME_VI, f"{waited:.0f}s")

    # Live: A hosts; S sends the designer gift; D watches the overlay.
    st, mineB = gw(A, "GET", "broadcast", "/v1/me/broadcasts")
    for x in (mineB or {}).get("items", []):
        if x["state"] in ("DRAFT", "STARTING", "LIVE", "RECONNECTING"):
            gw(A, "POST", "broadcast", f"/v1/broadcasts/{x['id']}/end")
    st, bc = gw(A, "POST", "broadcast", "/v1/broadcasts", {"origin_type": "PERSONAL", "title": f"Designer gifts {TAG}", "audience": "PUBLIC",
                                                            "discoverable": True, "orientation": "LANDSCAPE", "gifts_enabled": True})
    bid = bc["id"]
    A.goto(BASE + f"/app/live/studio?id={bid}")
    A.get_by_role("button", name=re.compile("Join the stage|Lên sân khấu")).click()
    expect(A.get_by_role("button", name=re.compile("Go live now|Bắt đầu phát"))).to_be_enabled(timeout=30000)
    A.get_by_role("button", name=re.compile("Go live now|Bắt đầu phát")).click()
    expect(A.locator("[data-testid=live-state]")).to_have_attribute("data-state", "LIVE", timeout=120000)
    D.goto(BASE + f"/app/live/{bid}")
    expect(D.get_by_role("textbox", name=re.compile("Say something|Nói gì đó"))).to_be_enabled(timeout=30000)
    gw(S, "POST", "commerce", "/v1/wallet/daily-grant")
    st, w0 = gw(S, "GET", "commerce", "/v1/wallet")
    st, rc = gw(S, "POST", "commerce", f"/v1/broadcasts/{bid}/gifts", {"gift_id": offered["id"], "quantity": 1}, {"Idempotency-Key": f"dz-{TAG}-1"})
    check("a viewer sends the designer gift", st == 201 and rc["total"] == 15 and rc["effect"]["item_id"] == g["item_id"], (st, rc))
    try:
        expect(D.locator("[data-testid=gift-banner]").first).to_contain_text(re.compile(re.escape(NAME_VI) + "|" + re.escape(NAME_EN)), timeout=10000)
        check("another viewer sees the designer gift's banner", True)
    except Exception:  # noqa: BLE001
        check("another viewer sees the designer gift's banner", False)
    try:
        expect(D.locator("[data-testid=gift-effect]").first).to_be_visible(timeout=5000)
        check("the designer's effect plays over the stream", True)
    except Exception:  # noqa: BLE001
        check("the designer's effect plays over the stream", False)
    D.screenshot(path=os.path.join(SHOTS, "designer-gift-live.png"))
    st, w1 = gw(S, "GET", "commerce", "/v1/wallet")
    check("charged the designer's price", w1["balance"] == w0["balance"] - 15, (w0["balance"], w1["balance"]))

    # Price change → new sends pay the new price; the old receipt keeps its price.
    st, cur = gw(D, "GET", "cosmetics", "/v1/designer/gift-effects")
    g = next(x for x in cur["items"] if x["slug"] == g["slug"])
    st, g2 = gw(D, "PUT", "cosmetics", f"/v1/designer/gift-effects/{g['slug']}", {"rarity": g["rarity"], "name": g["name"], "render": g["render"],
                                                                               "price": 20, "tier": g["tier"], "expected_version": g["version"]})
    check("designer changes the price", st == 200 and g2["price"] == 20, st)
    st, _ = gw(D, "PUT", "cosmetics", f"/v1/designer/gift-effects/{g['slug']}", {"rarity": g["rarity"], "name": g["name"], "render": g["render"],
                                                                              "price": 30, "tier": g["tier"], "expected_version": g["version"]})
    check("a stale edit is a version conflict", st == 409, st)
    repriced, waited = wait_gift(S, lambda x: x["sku"] == g["slug"] and x["price"] == 20)
    check("Commerce picks up the new price", repriced is not None, f"{waited:.0f}s")
    st, rcs = gw(S, "GET", "commerce", "/v1/me/gift-receipts?limit=5")
    check("the earlier receipt keeps the price it was sent at", next(x for x in rcs["items"] if x["id"] == rc["id"])["total"] == 15)

    # Retire → no longer offered or sendable.
    st, g3 = gw(D, "POST", "cosmetics", f"/v1/designer/gift-effects/{g['slug']}/retire", {"expected_version": g2["version"]})
    check("designer retires the gift", st == 200 and g3["status"] == "RETIRED", st)
    t0 = time.time()
    gone = False
    while time.time() - t0 < 150 and not gone:
        st, gifts = gw(S, "GET", "commerce", "/v1/gifts")
        gone = all(x["sku"] != g["slug"] for x in gifts["items"])
        if not gone:
            time.sleep(3)
    check("a retired gift leaves the tray", gone, f"{time.time() - t0:.0f}s")
    st, err = gw(S, "POST", "commerce", f"/v1/broadcasts/{bid}/gifts", {"gift_id": offered["id"], "quantity": 1}, {"Idempotency-Key": f"dz-{TAG}-2"})
    check("a retired gift cannot be sent", st == 404, st)
    st, fx = gw(D, "GET", "cosmetics", f"/v1/gift-effects?refs={g['item_id']}:1")
    check("its pinned revision still renders for old receipts", st == 200 and len(fx["items"]) == 1, st)
    gw(A, "POST", "broadcast", f"/v1/broadcasts/{bid}/end")
    b.close()

failed = [n for n, ok in results if not ok]
print(f"\n{len(results) - len(failed)}/{len(results)} passed")
if failed:
    print("failed:", failed)
