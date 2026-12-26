"""Live social E2E: the gift tray hides behind the gift button; full screen
keeps the realtime chat on the right; "Invite friends" copies the link and
counts the share; a friend gets a "went live" notification; a designer
places a gift off-centre and viewers see it there."""
import os
import re
import time
import uuid

from playwright.sync_api import expect, sync_playwright

exec(open(os.path.join(os.path.dirname(__file__), "e2e_glints.py"), encoding="utf-8").read().split("tmp = Path(")[0])

TAG = uuid.uuid4().hex[:5]
SHOTS = os.path.join(os.path.dirname(__file__), "glints-ui")

with sync_playwright() as p:
    b = p.chromium.launch(headless=True, executable_path=EXE, args=[
        "--use-fake-device-for-media-stream", "--use-fake-ui-for-media-stream", "--autoplay-policy=no-user-gesture-required"])
    A = login(b, "pham.an@demo.glitch.test")
    A.context.grant_permissions(["camera", "microphone"], origin=BASE)
    B = login(b, "vu.thu.phuong@demo.glitch.test")
    B.context.grant_permissions(["clipboard-read", "clipboard-write"], origin=BASE)
    # Desktop headless has no share sheet everywhere: force the copy-link path.
    B.context.add_init_script("Object.defineProperty(navigator, 'share', { value: undefined, configurable: true })")
    C = login(b, "ly.kim.hanh@demo.glitch.test")  # designer + second viewer

    st, ame = gw(A, "GET", "identity", "/me")
    st, bme = gw(B, "GET", "identity", "/me")
    st, rel = gw(A, "GET", "identity", f"/me/friends/{bme['id']}")
    if (rel or {}).get("relation") != "FRIENDS":
        gw(A, "POST", "identity", "/me/friends", {"user_id": bme["id"]})
        gw(B, "POST", "identity", f"/me/friends/{ame['id']}/accept")
        st, rel = gw(A, "GET", "identity", f"/me/friends/{bme['id']}")
    check("A and B are friends", (rel or {}).get("relation") == "FRIENDS", rel)

    # Designer: a gift placed in the top-right area of the stream.
    st, g = gw(C, "POST", "cosmetics", "/v1/designer/gift-effects", {"rarity": "RARE", "name": {"en": f"Corner {TAG}", "vi": f"Góc {TAG}"},
                                                                     "render": {"asset": "pvfx/ui/star-burst-pickup", "offset": [0.3, -0.3]},
                                                                     "price": 5, "tier": "SMALL"})
    check("designer saves a gift with a position", st == 200 and g["render"].get("offset") == [0.3, -0.3], (st, g))
    st, g = gw(C, "POST", "cosmetics", f"/v1/designer/gift-effects/{g['slug']}/publish", {"expected_version": g["version"]})
    t0 = time.time()
    offered = None
    while time.time() - t0 < 150 and not offered:
        st, gifts = gw(B, "GET", "commerce", "/v1/gifts")
        offered = next((x for x in gifts.get("items", []) if x["sku"] == g["slug"]), None)
        if not offered:
            time.sleep(3)
    check("positioned gift offered", offered is not None, f"{time.time() - t0:.0f}s")

    # A goes live.
    st, mine = gw(A, "GET", "broadcast", "/v1/me/broadcasts")
    for x in (mine or {}).get("items", []):
        if x["state"] in ("DRAFT", "STARTING", "LIVE", "RECONNECTING"):
            gw(A, "POST", "broadcast", f"/v1/broadcasts/{x['id']}/end")
    st, bc = gw(A, "POST", "broadcast", "/v1/broadcasts", {"origin_type": "PERSONAL", "title": f"Friends night {TAG}", "audience": "PUBLIC",
                                                            "discoverable": True, "orientation": "LANDSCAPE", "gifts_enabled": True})
    bid = bc["id"]
    A.goto(BASE + f"/app/live/studio?id={bid}")
    A.get_by_role("button", name=re.compile("Join the stage|Lên sân khấu")).click()
    expect(A.get_by_role("button", name=re.compile("Go live now|Bắt đầu phát"))).to_be_enabled(timeout=30000)
    A.get_by_role("button", name=re.compile("Go live now|Bắt đầu phát")).click()
    expect(A.locator("[data-testid=live-state]")).to_have_attribute("data-state", "LIVE", timeout=120000)

    # Friend notification.
    t0 = time.time()
    note = None
    while time.time() - t0 < 30 and not note:
        st, ns = gw(B, "GET", "notification", "/v1/notifications?limit=20")
        note = next((n for n in (ns or {}).get("items", []) if n["type"] == "LIVE_STARTED" and n["object_id"] == bid), None)
        if not note:
            time.sleep(1)
    check("friend B is notified that A went live", note is not None and note["actor_user_id"] == ame["id"], f"{time.time() - t0:.1f}s")
    st, ns = gw(C, "GET", "notification", "/v1/notifications?limit=50")
    check("a non-friend is not notified", all(not (n["type"] == "LIVE_STARTED" and n["object_id"] == bid) for n in ns.get("items", [])))
    B.goto(BASE + "/app/notifications")
    try:
        row = B.get_by_text(re.compile("is live now|đang phát trực tiếp")).first
        expect(row).to_be_visible(timeout=15000)
        row.click()
        B.wait_for_url(re.compile(f"/app/live/{bid}"), timeout=15000)
        check("the notification opens the live", True)
    except Exception as e:  # noqa: BLE001
        check("the notification opens the live", False, str(e)[:120])
        B.goto(BASE + f"/app/live/{bid}")

    # Watch page: tray hidden until the gift button.
    B.wait_for_function("() => { const v = document.querySelector('[data-testid=live-video]'); return v && v.readyState >= 2; }", timeout=60000)
    check("gift tray hidden by default", B.locator("[data-testid=gift-tray]").count() == 0)
    B.locator("[data-testid=gift-toggle]").click()
    expect(B.locator("[data-testid=gift-tray]")).to_be_visible(timeout=10000)
    check("gift button opens the tray over the player", True)
    B.screenshot(path=os.path.join(SHOTS, "live-gift-button.png"))
    B.locator("[data-testid=gift-toggle]").click()
    expect(B.locator("[data-testid=gift-tray]")).to_have_count(0)
    check("gift button closes it", True)

    # Share: copy link → toast, count.
    B.locator("[data-testid=live-share]").click()
    try:
        expect(B.get_by_text(re.compile("Link copied|Đã sao chép liên kết"))).to_be_visible(timeout=10000)
        clip = B.evaluate("() => navigator.clipboard.readText()")
        check("invite link copied", clip.endswith(f"/app/live/{bid}"), clip)
    except Exception as e:  # noqa: BLE001
        check("invite link copied", False, str(e)[:120])
    try:
        expect(B.locator("[data-testid=live-share-count]")).to_contain_text("1", timeout=10000)
        check("share counted on the broadcast", True)
    except Exception:  # noqa: BLE001
        check("share counted on the broadcast", False)
    st, d = gw(A, "GET", "broadcast", f"/v1/broadcasts/{bid}")
    check("host sees share_count", d.get("share_count") == 1, d.get("share_count"))
    st, _ = gw(B, "POST", "broadcast", f"/v1/broadcasts/{bid}/shares", {"channel": "SPAM"})
    check("unknown share channel refused", st == 400, st)

    # Full screen with realtime chat on the right.
    C.goto(BASE + f"/app/live/{bid}")
    expect(C.get_by_role("textbox", name=re.compile("Say something|Nói gì đó"))).to_be_enabled(timeout=30000)
    expect(B.get_by_role("textbox", name=re.compile("Say something|Nói gì đó"))).to_be_enabled(timeout=30000)
    B.locator("[data-testid=live-fullscreen]").click()
    try:
        expect(B.locator("[data-testid=live-stage]")).to_have_attribute("data-fullscreen", "true", timeout=5000)
        check("full screen on", True)
    except Exception:  # noqa: BLE001
        check("full screen on", False)
    box = C.get_by_role("textbox", name=re.compile("Say something|Nói gì đó"))
    box.fill(f"fullscreen hello {TAG}")
    box.press("Enter")
    try:
        expect(B.get_by_text(f"fullscreen hello {TAG}")).to_be_visible(timeout=10000)
        lines = B.locator("[data-testid=live-chat-lines]").bounding_box()
        video = B.locator("[data-testid=live-video]").bounding_box()
        check("chat arrives in realtime on the right in full screen", lines and video and lines["x"] > video["x"] + video["width"] - 5, (lines, video))
    except Exception as e:  # noqa: BLE001
        check("chat arrives in realtime on the right in full screen", False, str(e)[:120])
    B.screenshot(path=os.path.join(SHOTS, "live-fullscreen-chat.png"))

    # Positioned gift: B sends from the API and sees the effect top-right in full screen.
    S = login(b, "adolf.textor@demo.glitch.test")  # a sender with Flares left
    st, rc = gw(S, "POST", "commerce", f"/v1/broadcasts/{bid}/gifts", {"gift_id": offered["id"], "quantity": 1}, {"Idempotency-Key": f"pos-{TAG}"})
    try:
        fx = B.locator("[data-testid=gift-effect]").first
        expect(fx).to_be_visible(timeout=10000)
        left, top = float(fx.get_attribute("data-left")), float(fx.get_attribute("data-top"))
        check("the gift appears where the designer placed it", abs(left - 80) < 1 and abs(top - 20) < 1, (left, top))
    except Exception as e:  # noqa: BLE001
        check("the gift appears where the designer placed it", False, f"{st} {rc} {str(e)[:100]}")
    B.screenshot(path=os.path.join(SHOTS, "live-fullscreen-gift.png"))
    B.keyboard.press("Escape")
    gw(A, "POST", "broadcast", f"/v1/broadcasts/{bid}/end")
    gw(C, "POST", "cosmetics", f"/v1/designer/gift-effects/{g['slug']}/retire", {"expected_version": g["version"]})
    b.close()

failed = [n for n, ok in results if not ok]
print(f"\n{len(results) - len(failed)}/{len(results)} passed")
if failed:
    print("failed:", failed)
