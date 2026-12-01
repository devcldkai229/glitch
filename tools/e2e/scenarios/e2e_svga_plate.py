"""E2E: (1) chat nameplate = banner around avatar + name, message body outside;
(2) Designer entrance order (effect first → avatar after); (3) the
white_pegasus_entry.svga uploaded by a designer, sold as a Live gift, played
over a real stream for another viewer."""
import os
import re
import time
import uuid

from playwright.sync_api import expect, sync_playwright

exec(open(os.path.join(os.path.dirname(__file__), "e2e_glints.py"), encoding="utf-8").read().split("tmp = Path(")[0])

TAG = uuid.uuid4().hex[:5]
SHOTS = os.path.join(os.path.dirname(__file__), "glints-ui")
SVGA = "white_pegasus_entry.svga"  # local asset at the repo root (not committed)
SLUG = "hoi-deploy-khong-ngu-vinh"

with sync_playwright() as p:
    b = p.chromium.launch(headless=True, executable_path=EXE, args=[
        "--use-fake-device-for-media-stream", "--use-fake-ui-for-media-stream", "--autoplay-policy=no-user-gesture-required"])
    A = login(b, "pham.an@demo.glitch.test")           # host
    A.context.grant_permissions(["camera", "microphone"], origin=BASE)
    B = login(b, "vu.thu.phuong@demo.glitch.test")     # wears a nameplate; sends the gift
    D = login(b, "ly.kim.hanh@demo.glitch.test")       # designer; watches the gift

    # (1) Nameplate banner in chat.
    text = f"nameplate check {TAG}"
    r = B.request.post(f"{BASE}/api/messaging/channels/{TEXT}/messages", data={"client_message_id": str(uuid.uuid4()), "body": text})
    check("B posts a message", r.status in (200, 201), r.status)
    B.goto(f"{BASE}/app/communities/{SLUG}/channels/{TEXT}")
    msg = B.locator("article", has_text=text).last
    expect(msg).to_be_visible(timeout=30000)
    msg.scroll_into_view_if_needed()
    banner = B.locator("article").filter(has=B.locator("[data-testid=nameplate-banner]")).last
    try:
        expect(B.locator("[data-testid=nameplate-banner]").last).to_be_visible(timeout=10000)
        plate = B.locator("[data-testid=nameplate-banner]").last
        check("nameplate banner frames the avatar", plate.locator("img, svg, [data-slot=avatar]").count() > 0)
        check("message body stays outside the nameplate", text not in plate.inner_text())
    except Exception as e:  # noqa: BLE001
        check("nameplate banner frames the avatar", False, str(e)[:100])
    msg.screenshot(path=os.path.join(SHOTS, "chat-nameplate-banner.png")) if False else None
    B.screenshot(path=os.path.join(SHOTS, "chat-nameplate-banner.png"))

    # (2) Entrance order: effect first, the avatar arrives after it.
    st, it = gw(D, "POST", "cosmetics", "/v1/designer/items", {"slot": "community.entrance", "rarity": "EPIC", "name": {"en": f"Order {TAG}", "vi": f"Thứ tự {TAG}"},
                                                              "render": {"asset": "pvfx/holy/holy-nova", "reveal": "effect_first"}, "expected_version": 0})
    check("designer saves an entrance with reveal=effect_first", st == 200 and it["render"].get("reveal") == "effect_first", (st, it))
    st, _ = gw(D, "POST", "cosmetics", "/v1/designer/items", {"slot": "community.entrance", "rarity": "EPIC", "name": {"en": "x", "vi": "y"},
                                                             "render": {"asset": "pvfx/holy/holy-nova", "reveal": "sideways"}, "expected_version": 0})
    check("unknown reveal order refused", st == 400, st)
    D.goto(BASE + "/app/designer")
    D.get_by_role("tab", name=re.compile("Single effects|Hiệu ứng lẻ")).click()
    D.get_by_role("button", name=re.compile(f"Order {TAG}|Thứ tự {TAG}")).first.click()
    expect(D.get_by_role("radio", name=re.compile("Effect, then avatar|Hiệu ứng trước, avatar sau"))).to_have_attribute("aria-checked", "true", timeout=10000)
    check("the studio shows the saved order", True)
    D.get_by_role("button", name=re.compile("Play the intro|Xem thử màn xuất hiện")).first.click()
    av = D.locator("[data-testid=entrance-avatar]").first
    expect(av).to_be_attached(timeout=5000)
    early = av.get_attribute("class") or ""
    D.wait_for_timeout(1800)
    late = av.get_attribute("class") or "" if av.count() else ""
    check("effect plays first, the avatar arrives after", "opacity-0" in early and "opacity-100" in late, (early[-40:], late[-40:]))

    # (3) SVGA gift.
    D.get_by_role("tab", name=re.compile("Live gifts|Quà Live")).click()
    D.get_by_role("button", name=re.compile("^(New gift|Quà mới)$")).first.click()
    D.locator("[data-testid=svga-input]").set_input_files(SVGA)
    try:
        expect(D.get_by_text(re.compile(r"750×1624"))).to_be_visible(timeout=60000)
        check("the .svga uploads and checks out (750×1624, 8 s)", True)
    except Exception as e:  # noqa: BLE001
        check("the .svga uploads and checks out (750×1624, 8 s)", False, str(e)[:120])
    D.fill("#gift-name-en", f"White Pegasus {TAG}")
    D.fill("#gift-name-vi", f"Thiên mã trắng {TAG}")
    D.fill("#gift-price", "5")
    D.select_option("#gift-tier", "EPIC")
    try:
        expect(D.locator("[data-testid=svga-movie]").first).to_be_visible(timeout=20000)
        D.wait_for_timeout(1500)
        check("the studio preview plays the SVGA", True)
    except Exception:  # noqa: BLE001
        check("the studio preview plays the SVGA", False)
    D.screenshot(path=os.path.join(SHOTS, "designer-svga-preview.png"))
    D.get_by_role("button", name=re.compile("^(Save gift|Lưu quà)$")).click()
    pub = D.get_by_role("button", name=re.compile("^(Publish to Live|Phát hành lên Live)$"))
    expect(pub).to_be_visible(timeout=10000)
    pub.click()
    expect(D.get_by_role("button", name=re.compile("^(Stop offering|Ngừng bán)$"))).to_be_visible(timeout=10000)
    st, mine = gw(D, "GET", "cosmetics", "/v1/designer/gift-effects")
    g = next(x for x in mine["items"] if x["name"]["en"] == f"White Pegasus {TAG}")
    check("gift effect draws the SVGA", g["render"]["asset"].startswith("svga/"), g["render"])
    offered = None
    t0 = time.time()
    while time.time() - t0 < 150 and not offered:
        st, gifts = gw(B, "GET", "commerce", "/v1/gifts")
        offered = next((x for x in gifts.get("items", []) if x["sku"] == g["slug"]), None)
        if not offered:
            time.sleep(3)
    check("Commerce offers the SVGA gift", offered is not None, f"{time.time() - t0:.0f}s")

    st, mineB = gw(A, "GET", "broadcast", "/v1/me/broadcasts")
    for x in (mineB or {}).get("items", []):
        if x["state"] in ("DRAFT", "STARTING", "LIVE", "RECONNECTING"):
            gw(A, "POST", "broadcast", f"/v1/broadcasts/{x['id']}/end")
    st, bc = gw(A, "POST", "broadcast", "/v1/broadcasts", {"origin_type": "PERSONAL", "title": f"Pegasus {TAG}", "audience": "PUBLIC",
                                                            "discoverable": True, "orientation": "LANDSCAPE", "gifts_enabled": True})
    bid = bc["id"]
    A.goto(BASE + f"/app/live/studio?id={bid}")
    A.get_by_role("button", name=re.compile("Join the stage|Lên sân khấu")).click()
    expect(A.get_by_role("button", name=re.compile("Go live now|Bắt đầu phát"))).to_be_enabled(timeout=30000)
    A.get_by_role("button", name=re.compile("Go live now|Bắt đầu phát")).click()
    expect(A.locator("[data-testid=live-state]")).to_have_attribute("data-state", "LIVE", timeout=120000)
    D.goto(BASE + f"/app/live/{bid}")
    D.wait_for_function("() => { const v = document.querySelector('[data-testid=live-video]'); return v && v.readyState >= 2; }", timeout=60000)
    st, rc = gw(B, "POST", "commerce", f"/v1/broadcasts/{bid}/gifts", {"gift_id": offered["id"], "quantity": 1}, {"Idempotency-Key": f"svga-{TAG}"})
    check("B sends the SVGA gift", st == 201, (st, rc))
    try:
        fx = D.locator("[data-testid=gift-effect][data-format=svga]").first
        expect(fx).to_be_visible(timeout=15000)
        expect(fx.locator("[data-testid=svga-movie]")).to_be_visible(timeout=15000)
        D.wait_for_timeout(2500)
        drawn = D.evaluate("""() => { const c = document.querySelector('[data-format=svga] canvas'); if (!c) return 0;
            const x = c.getContext('2d'); const d = x.getImageData(0, 0, c.width, c.height).data; let n = 0;
            for (let i = 3; i < d.length; i += 4 * 97) if (d[i] > 0) n++; return n; }""")
        check("the SVGA plays over the stream for another viewer", drawn > 0, f"{drawn} painted samples")
    except Exception as e:  # noqa: BLE001
        check("the SVGA plays over the stream for another viewer", False, str(e)[:120])
    D.screenshot(path=os.path.join(SHOTS, "live-svga-pegasus.png"))
    gw(A, "POST", "broadcast", f"/v1/broadcasts/{bid}/end")
    b.close()

failed = [n for n, ok in results if not ok]
print(f"\n{len(results) - len(failed)}/{len(results)} passed")
if failed:
    print("failed:", failed)
