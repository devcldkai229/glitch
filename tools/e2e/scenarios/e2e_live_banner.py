"""E2E: a landscape live is a big 16:9 screen; a designer lays out a LEGENDARY
banner on the real live player (drag, 4-corner stretch, text box, sample
line running), saves it, and a viewer sees a sent gift use that layout.
H hosts (adolf.textor), D designs (ly.kim.hanh), V watches/sends (nguyen.my.tam).
Test broadcasts and the test gift are removed afterwards."""
import os
import re
import subprocess
import time
import uuid

from playwright.sync_api import expect, sync_playwright

exec(open(os.path.join(os.path.dirname(__file__), "e2e_coin.py"), encoding="utf-8").read().split("test_gift = None")[0])
SHOTS = os.path.join(os.path.dirname(__file__), "glints-ui")


def drag(pg, loc, dx, dy):
    bb = loc.bounding_box()
    x, y = bb["x"] + bb["width"] / 2, bb["y"] + bb["height"] / 2
    pg.mouse.move(x, y)
    pg.mouse.down()
    pg.mouse.move(x + dx / 2, y + dy / 2, steps=4)
    pg.mouse.move(x + dx, y + dy, steps=4)
    pg.mouse.up()


test_gift = None
with sync_playwright() as p:
    b = p.chromium.launch(headless=True, executable_path=EXE, args=[
        "--use-fake-device-for-media-stream", "--use-fake-ui-for-media-stream", "--autoplay-policy=no-user-gesture-required"])
    H = login(b, "adolf.textor@demo.glitch.test")
    H.context.grant_permissions(["camera", "microphone"], origin=BASE)
    D = login(b, "ly.kim.hanh@demo.glitch.test")
    V = login(b, "nguyen.my.tam@demo.glitch.test")
    for pg in (D, V):
        pg.set_viewport_size({"width": 1600, "height": 950})

    # 1. Landscape: a big 16:9 player, no gifts.
    room = go_live(H, f"E2E coin ngang {TAG}", "LANDSCAPE")
    V.goto(BASE + f"/app/live/{room}")
    frame = V.locator("[data-testid=live-frame]")
    expect(frame).to_have_attribute("data-orientation", "LANDSCAPE", timeout=30000)
    V.wait_for_function("() => { const v = document.querySelector('[data-testid=live-video]'); return v && v.readyState >= 2; }", timeout=60000)
    fb = frame.bounding_box()
    check("landscape live is 16:9", abs(fb["width"] / fb["height"] - 16 / 9) < 0.03, (round(fb["width"]), round(fb["height"])))
    check("landscape live is big (wider than tall, > 800px)", fb["width"] > 800, round(fb["width"]))
    check("no gift button on a landscape live", V.locator("[data-testid=gift-toggle]").count() == 0)
    V.screenshot(path=os.path.join(SHOTS, "live-landscape.png"))

    # 2. A LEGENDARY test gift, published.
    st, g = gw(D, "POST", "cosmetics", "/v1/designer/gift-effects", {"rarity": "LEGENDARY", "name": {"en": f"E2E Crown {TAG}", "vi": f"E2E Vương miện {TAG}"},
                                                                     "render": {"asset": "pvfx/holy/halo-crown"}, "price": 1, "tier": "MEDIUM"})
    test_gift = g["slug"]
    st, g = gw(D, "POST", "cosmetics", f"/v1/designer/gift-effects/{test_gift}/publish", {"expected_version": g["version"]})
    check("test LEGENDARY gift published", st == 200 and g["status"] == "PUBLISHED", st)

    # 3. The designer edits the banner on the landscape live itself.
    D.goto(BASE + f"/app/live/{room}")
    edit = D.locator("[data-testid=live-banner-edit]")
    expect(edit).to_be_visible(timeout=30000)
    check("viewers who are not designers get no banner tool", V.locator("[data-testid=live-banner-edit]").count() == 0)
    edit.click()
    ed = D.locator("[data-testid=live-banner-editor]")
    expect(ed).to_be_visible()
    D.select_option("[data-testid=live-banner-gift]", test_gift)
    box = D.locator("[data-testid=live-banner-box]")
    expect(box).to_be_visible()
    s1 = D.locator("[data-testid=live-banner-sample]")
    t0 = D.evaluate("() => getComputedStyle(document.querySelector('[data-testid=live-banner-sample]')).transform")
    D.wait_for_timeout(700)
    t1 = D.evaluate("() => getComputedStyle(document.querySelector('[data-testid=live-banner-sample]')).transform")
    check("the sample line runs", t0 != t1 and "E2E" in s1.inner_text(), (t0, t1))
    b0 = box.bounding_box()
    # move the banner down by drag on its edge (top-left area outside the text box)
    D.mouse.move(b0["x"] + 6, b0["y"] + b0["height"] / 2)
    D.mouse.down()
    D.mouse.move(b0["x"] + 6, b0["y"] + b0["height"] / 2 + 60, steps=6)
    D.mouse.up()
    b1 = box.bounding_box()
    check("the banner moves on the player", b1["y"] - b0["y"] > 40, (round(b0["y"]), round(b1["y"])))
    se = box.locator("> [data-corner=se]")
    drag(D, se, -120, 30)
    b2 = box.bounding_box()
    check("a corner stretches the banner", b2["width"] < b1["width"] - 80 and b2["height"] > b1["height"] + 15,
          ((round(b1["width"]), round(b1["height"])), (round(b2["width"]), round(b2["height"]))))
    tx = D.locator("[data-testid=live-banner-text]")
    tb0 = tx.bounding_box()
    drag(D, tx.locator("> [data-corner=nw]"), 20, 4)
    tb1 = tx.bounding_box()
    check("the text box stretches from a corner", tb1["width"] < tb0["width"] - 10, (round(tb0["width"]), round(tb1["width"])))
    D.locator("[data-testid=live-banner-font]").fill("140")
    D.locator("[data-testid=live-banner-play]").click()
    D.wait_for_timeout(300)
    check("the sample line stops on demand", D.evaluate("() => document.querySelector('[data-testid=live-banner-sample]').getAnimations().length") == 0)
    D.locator("[data-testid=live-banner-play]").click()
    D.screenshot(path=os.path.join(SHOTS, "live-banner-editor-landscape.png"))
    puts = []
    D.on("response", lambda r: puts.append((r.request.method, r.status, r.url.split("/gw/")[-1][:60])) if "gift-effects" in r.url and r.request.method != "GET" else None)
    print("DBG save enabled", D.locator("[data-testid=live-banner-save]").is_enabled())
    D.locator("[data-testid=live-banner-save]").click()
    D.wait_for_timeout(2500)
    print("DBG puts", puts, "toasts", D.locator("[data-sonner-toast]").all_inner_texts())
    expect(D.locator("[data-testid=live-banner-save]")).to_be_disabled(timeout=10000)
    st, mine = gw(D, "GET", "cosmetics", "/v1/designer/gift-effects")
    saved = next(x for x in mine["items"] if x["slug"] == test_gift)
    ban = saved["render"].get("banner")
    fbD = D.locator("[data-testid=live-frame]").bounding_box()
    check("the layout is saved as drawn", bool(ban) and abs(ban["box"][1] - (b2["y"] - fbD["y"]) / fbD["height"]) < 0.01 and abs(ban["font"] - 1.4) < 0.01,
          (ban, round((b2["y"] - fbD["y"]) / fbD["height"], 3)))
    check("a published gift gets a new revision", saved["revision"] >= 2, saved["revision"])
    D.locator("[data-testid=live-banner-close]").click()
    check("closing leaves the player", D.locator("[data-testid=live-banner-editor]").count() == 0)
    gw(H, "POST", "broadcast", f"/v1/broadcasts/{room}/end")

    # 4. A vertical live: the editor works there too; a sent gift uses the saved layout.
    room = go_live(H, f"E2E coin doc {TAG}")
    D.goto(BASE + f"/app/live/{room}")
    D.locator("[data-testid=live-banner-edit]").click()
    D.select_option("[data-testid=live-banner-gift]", test_gift)
    expect(D.locator("[data-testid=live-banner-box]")).to_be_visible()
    D.locator("[data-testid=live-banner-fold]").click()
    D.wait_for_timeout(1500)
    pf = D.locator("[data-testid=live-banner-fold]").locator("xpath=../..").bounding_box()
    fr = D.locator("[data-testid=live-frame]").bounding_box()
    check("the folded panel frees the player", pf["height"] < fr["height"] * 0.1, (round(pf["height"]), round(fr["height"])))
    D.screenshot(path=os.path.join(SHOTS, "live-banner-editor-portrait.png"))
    gap = D.evaluate("() => { const e = document.querySelector('[data-testid=live-chat-lines]'); return e.offsetWidth - e.clientWidth; }")
    check("no second scrollbar in the chat", gap == 0, gap)
    D.locator("[data-testid=live-banner-close]").click()

    deadline = time.time() + 90
    gift = None
    while time.time() < deadline:
        st, gifts = gw(V, "GET", "commerce", "/v1/gifts")
        gift = next((x for x in gifts["items"] if x["sku"] == test_gift and x["effect"]["revision"] == saved["revision"]), None)
        if gift:
            break
        V.wait_for_timeout(5000)
    check("Commerce pins the new revision", gift is not None)
    if gift:
        V.goto(BASE + f"/app/live/{room}")
        expect(V.locator("[data-testid=live-frame]")).to_have_attribute("data-orientation", "PORTRAIT", timeout=30000)
        V.wait_for_timeout(2000)
        gw(V, "POST", "commerce", f"/v1/broadcasts/{room}/gifts", {"gift_id": gift["id"], "quantity": 1}, {"Idempotency-Key": f"lb-{TAG}"})
        banner = V.locator("[data-testid=legendary-banner]")
        expect(banner).to_be_visible(timeout=15000)
        V.wait_for_timeout(800)
        fb = V.locator("[data-testid=live-frame]").bounding_box()
        bb = banner.bounding_box()
        check("viewers see the banner where the designer put it",
              abs((bb["y"] - fb["y"]) / fb["height"] - ban["box"][1]) < 0.02 and abs(bb["width"] / fb["width"] - ban["box"][2]) < 0.02,
              (round((bb["y"] - fb["y"]) / fb["height"], 3), ban["box"]))
        V.screenshot(path=os.path.join(SHOTS, "live-banner-viewer.png"))
    gw(H, "POST", "broadcast", f"/v1/broadcasts/{room}/end")
    b.close()

out = subprocess.run(["uv", "run", "--no-project", "python", os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "..", "load", "cleanup.py"), "E2E coin"], capture_output=True, text=True)
check("test broadcasts deleted", sql("SELECT count(*) FROM broadcast.broadcasts WHERE title LIKE 'E2E coin%'") == "0", out.stdout.strip()[-120:])
if test_gift:
    sql(f"UPDATE cosmetics.items SET status = 'RETIRED', updated_at = now(), version = version + 1 WHERE slug = '{test_gift}'")
    sql(f"UPDATE commerce.gift_definitions SET state = 'RETIRED', updated_at = now(), version = version + 1 WHERE sku = '{test_gift}'")
    check("test gift retired", sql(f"SELECT status FROM cosmetics.items WHERE slug = '{test_gift}'") == "RETIRED")
failed = [n for n, ok in results if not ok]
print(f"\n{len(results) - len(failed)}/{len(results)} passed")
if failed:
    print("failed:", failed)
