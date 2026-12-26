"""E2E: stretch an SVGA gift from its corners in Designer Studio; its sounds
(stored apart from the frames) play on the live overlay once the viewer turned
the sound on, and never for a muted viewer."""
import os
import re
import time
import uuid

from playwright.sync_api import expect, sync_playwright

exec(open(os.path.join(os.path.dirname(__file__), "e2e_glints.py"), encoding="utf-8").read().split("tmp = Path(")[0])

TAG = uuid.uuid4().hex[:5]
SHOTS = os.path.join(os.path.dirname(__file__), "glints-ui")
SVGA = "white_pegasus_entry.svga"  # local asset at the repo root (not committed)


def drag(pg, loc, dx, dy):
    b = loc.bounding_box()
    x, y = b["x"] + b["width"] / 2, b["y"] + b["height"] / 2
    pg.mouse.move(x, y)
    pg.mouse.down()
    for i in range(1, 9):
        pg.mouse.move(x + dx * i / 8, y + dy * i / 8)
    pg.mouse.up()


with sync_playwright() as p:
    b = p.chromium.launch(headless=True, executable_path=EXE, args=[
        "--use-fake-device-for-media-stream", "--use-fake-ui-for-media-stream", "--autoplay-policy=no-user-gesture-required"])
    A = login(b, "pham.an@demo.glitch.test")
    A.context.grant_permissions(["camera", "microphone"], origin=BASE)
    B = login(b, "adolf.textor@demo.glitch.test")  # sender with Flares left
    D = login(b, "ly.kim.hanh@demo.glitch.test")
    audio_hits = {"D": 0}
    D.on("response", lambda r: audio_hits.__setitem__("D", audio_hits["D"] + 1) if "/audio/" in r.url and r.status == 200 else None)

    # Designer: upload (fills in the sounds of a movie stored before), stretch from two corners.
    D.goto(BASE + "/app/designer")
    D.get_by_role("tab", name=re.compile("Live gifts|Quà Live")).click()
    D.get_by_role("button", name=re.compile("^(New gift|Quà mới)$")).first.click()
    D.locator("[data-testid=svga-input]").set_input_files(SVGA)
    expect(D.get_by_text(re.compile(r"750×1624"))).to_be_visible(timeout=60000)
    st, lib = gw(D, "GET", "cosmetics", "/v1/designer/animations")
    peg = next((a for a in lib["items"] if a["width"] == 750 and a["audio"]), None)
    check("the movie's two sounds are kept with their timing", peg is not None and len(peg["audio"]) == 2 and peg["audio"][1]["start_ms"] == 5100,
          peg and peg["audio"])
    D.fill("#gift-name-en", f"Stretched Pegasus {TAG}")
    D.fill("#gift-name-vi", f"Thiên mã giãn {TAG}")
    D.fill("#gift-price", "1")
    D.select_option("#gift-tier", "EPIC")
    frame = D.locator("[data-testid=svga-frame]")
    expect(frame).to_be_visible(timeout=20000)
    D.locator("[data-testid=gift-stage]").scroll_into_view_if_needed()
    before = frame.bounding_box()
    drag(D, D.locator("[data-corner=se]"), 90, 0)      # wider to the right
    drag(D, D.locator("[data-corner=nw]"), -90, 0)     # and to the left
    after = frame.bounding_box()
    check("dragging the corners stretches the SVGA frame", after["width"] > before["width"] + 120, (round(before["width"]), round(after["width"])))
    expect(D.locator("[data-testid=svga-reset-size]")).to_contain_text("%")
    movie = D.locator("[data-testid=gift-stage] [data-testid=svga-movie]").first
    mb = movie.bounding_box()
    check("the movie fills the stretched frame", mb and abs(mb["width"] - after["width"]) < 12, (mb and round(mb["width"]), round(after["width"])))
    D.screenshot(path=os.path.join(SHOTS, "designer-svga-stretch.png"))
    D.get_by_role("button", name=re.compile("^(Save gift|Lưu quà)$")).click()
    pub = D.get_by_role("button", name=re.compile("^(Publish to Live|Phát hành lên Live)$"))
    expect(pub).to_be_visible(timeout=10000)
    pub.click()
    expect(D.get_by_role("button", name=re.compile("^(Stop offering|Ngừng bán)$"))).to_be_visible(timeout=10000)
    st, mine = gw(D, "GET", "cosmetics", "/v1/designer/gift-effects")
    g = next(x for x in mine["items"] if x["name"]["en"] == f"Stretched Pegasus {TAG}")
    box = g["render"].get("box")
    check("the stretched box is saved with the gift", box is not None and box[0] > box[1] * 0.4, g["render"])
    offered = None
    t0 = time.time()
    while time.time() - t0 < 150 and not offered:
        st, gifts = gw(B, "GET", "commerce", "/v1/gifts")
        offered = next((x for x in gifts.get("items", []) if x["sku"] == g["slug"]), None)
        if not offered:
            time.sleep(3)
    check("gift offered", offered is not None, f"{time.time() - t0:.0f}s")

    # Live: D watches. Muted first: no gift sound.
    st, mineB = gw(A, "GET", "broadcast", "/v1/me/broadcasts")
    for x in (mineB or {}).get("items", []):
        if x["state"] in ("DRAFT", "STARTING", "LIVE", "RECONNECTING"):
            gw(A, "POST", "broadcast", f"/v1/broadcasts/{x['id']}/end")
    st, bc = gw(A, "POST", "broadcast", "/v1/broadcasts", {"origin_type": "PERSONAL", "title": f"Sound {TAG}", "audience": "PUBLIC",
                                                            "discoverable": True, "orientation": "LANDSCAPE", "gifts_enabled": True})
    bid = bc["id"]
    A.goto(BASE + f"/app/live/studio?id={bid}")
    A.get_by_role("button", name=re.compile("Join the stage|Lên sân khấu")).click()
    expect(A.get_by_role("button", name=re.compile("Go live now|Bắt đầu phát"))).to_be_enabled(timeout=30000)
    A.get_by_role("button", name=re.compile("Go live now|Bắt đầu phát")).click()
    expect(A.locator("[data-testid=live-state]")).to_have_attribute("data-state", "LIVE", timeout=120000)
    D.goto(BASE + f"/app/live/{bid}")
    D.wait_for_function("() => { const v = document.querySelector('[data-testid=live-video]'); return v && v.readyState >= 2; }", timeout=60000)
    audio_hits["D"] = 0
    st, _ = gw(B, "POST", "commerce", f"/v1/broadcasts/{bid}/gifts", {"gift_id": offered["id"], "quantity": 1}, {"Idempotency-Key": f"mute-{TAG}"})
    check("gift sent to a muted viewer", st == 201, st)
    fx = D.locator("[data-testid=gift-effect][data-format=svga]").first
    expect(fx).to_be_visible(timeout=15000)
    check("the overlay uses the designer's box", fx.get_attribute("data-box") == ",".join(str(v) for v in box), (fx.get_attribute("data-box"), box))
    D.wait_for_timeout(6500)
    check("a muted viewer hears no gift sound", audio_hits["D"] == 0, audio_hits["D"])

    # Unmute (the user gesture), send again: both sounds play on the timeline.
    D.get_by_role("button", name=re.compile("Tap to unmute|Chạm để bật tiếng")).click()
    D.wait_for_timeout(500)
    gw(B, "POST", "commerce", "/v1/wallet/daily-grant")
    st, rc = gw(B, "POST", "commerce", f"/v1/broadcasts/{bid}/gifts", {"gift_id": offered["id"], "quantity": 1}, {"Idempotency-Key": f"sound-{TAG}"})
    check("gift sent to an unmuted viewer", st == 201, (st, rc))
    expect(D.locator("[data-testid=svga-movie][data-sound=on]").first).to_be_visible(timeout=15000)
    D.wait_for_timeout(1500)
    playing = D.evaluate("() => performance.getEntriesByType('resource').filter(e => e.name.includes('/audio/')).length")
    D.wait_for_timeout(5500)
    check("the first sound starts with the movie", playing >= 1, playing)
    both = D.evaluate("() => [...new Set(performance.getEntriesByType('resource').filter(e => e.name.includes('/audio/')).map(e => e.name.split('/audio/')[1]))]")
    check("both sounds play on the movie's timeline", sorted(both) == ["0", "1"], both)
    D.screenshot(path=os.path.join(SHOTS, "live-svga-stretched.png"))
    gw(A, "POST", "broadcast", f"/v1/broadcasts/{bid}/end")
    b.close()

failed = [n for n, ok in results if not ok]
print(f"\n{len(results) - len(failed)}/{len(results)} passed")
if failed:
    print("failed:", failed)
