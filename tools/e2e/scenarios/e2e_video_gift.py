"""E2E: a transparent WebM (AthenaGoddess.webm) becomes a Live gift in
Designer Studio (upload, preview, corner stretch, save, publish); a viewer
sees it play transparent with sound on Chrome (WebM) and as a Safari-class
browser (stacked MP4 drawn by WebGL); files serve Range requests. The gift
stays published for the owner to try; the test broadcast is deleted."""
import os
import re
import subprocess
import time
import uuid

from playwright.sync_api import expect, sync_playwright

exec(open(os.path.join(os.path.dirname(__file__), "e2e_glints.py"), encoding="utf-8").read().split("tmp = Path(")[0])
SHOTS = os.path.join(os.path.dirname(__file__), "glints-ui")
WEBM = "AthenaGoddess.webm"  # local asset at the repo root (not committed)
TAG = uuid.uuid4().hex[:5]
SAFARI_UA = ("Mozilla/5.0 (Macintosh; Intel Mac OS X 14_6) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.6 Safari/605.1.15")


def drag(pg, loc, dx, dy):
    b = loc.bounding_box()
    x, y = b["x"] + b["width"] / 2, b["y"] + b["height"] / 2
    pg.mouse.move(x, y)
    pg.mouse.down()
    for i in range(1, 9):
        pg.mouse.move(x + dx * i / 8, y + dy * i / 8)
    pg.mouse.up()


def play_checks(D, S):
    fx = D.locator("[data-testid=gift-effect][data-format=video]").first
    expect(fx).to_be_visible(timeout=15000)
    D.wait_for_function("() => { const v = document.querySelector('[data-testid=gift-effect] video'); return v && v.readyState >= 2 && v.currentTime > 0.3 && !v.muted; }", timeout=20000)
    check("Chrome viewer plays the transparent WebM with sound", D.locator("[data-testid=gift-effect] [data-testid=video-movie]").first.get_attribute("data-mode") == "webm")
    D.screenshot(path=os.path.join(SHOTS, "live-video-gift-chrome.png"))

    sfx = S.locator("[data-testid=gift-effect][data-format=video]").first
    expect(sfx).to_be_visible(timeout=15000)
    S.wait_for_function("() => { const v = document.querySelector('[data-testid=gift-effect] video'); return v && v.readyState >= 2 && v.currentTime > 0.3; }", timeout=20000)
    mode = S.locator("[data-testid=gift-effect] [data-testid=video-movie]").first.get_attribute("data-mode")
    size = S.evaluate("() => { const c = document.querySelector('[data-testid=gift-effect] canvas'); return c ? [c.width, c.height] : null; }")
    check("Safari-class viewer draws the stacked MP4 (540x960 canvas)", mode == "stacked" and size == [540, 960], (mode, size))
    S.screenshot(path=os.path.join(SHOTS, "live-video-gift-safari.png"))


bid = None
with sync_playwright() as p:
    b = p.chromium.launch(headless=True, executable_path=EXE, args=[
        "--use-fake-device-for-media-stream", "--use-fake-ui-for-media-stream", "--autoplay-policy=no-user-gesture-required"])
    D = login(b, "ly.kim.hanh@demo.glitch.test")
    D.set_viewport_size({"width": 1500, "height": 950})

    # 1) Designer: upload the WebM, preview it on the 9:16 stage, stretch, save, publish.
    D.goto(BASE + "/app/designer")
    D.get_by_role("tab", name=re.compile("Live gifts|Quà Live")).click()
    # Edit the Athena gift when it exists (made by an earlier run), else start a new one.
    existing = D.get_by_role("button").filter(has_text=re.compile("Athena"))
    try:
        existing.first.wait_for(timeout=10000)
    except Exception:  # noqa: BLE001
        pass
    editing = existing.count() > 0
    if editing:
        existing.first.click()
    else:
        D.get_by_role("button", name=re.compile("^(New gift|Quà mới)$")).first.click()
    t0 = time.time()
    D.locator("[data-testid=svga-input]").set_input_files(WEBM)
    expect(D.get_by_text(re.compile(r"AthenaGoddess (ready|sẵn sàng) · 540×960"))).to_be_visible(timeout=180000)
    check("upload transcodes the WebM to 540x960 (re-encodes a known file with the current settings)", True, f"{time.time() - t0:.1f}s")
    st, lib = gw(D, "GET", "cosmetics", "/v1/designer/animations")
    vid = next((a for a in lib["items"] if a["format"] == "VIDEO" and a["name"].startswith("AthenaGoddess")), None)
    check("the library lists it as a video with sound", vid is not None and vid["key"].startswith("video/") and vid["has_audio"], vid)
    D.fill("#gift-name-en", "Athena Goddess")
    D.fill("#gift-name-vi", "Nữ thần Athena")
    D.fill("#gift-price", "99")
    D.select_option("#gift-tier", "EPIC")
    stage = D.locator("[data-testid=gift-stage]")
    stage.scroll_into_view_if_needed()
    movie = stage.locator("[data-testid=video-movie]").first
    expect(movie).to_be_visible(timeout=30000)
    D.wait_for_function("() => { const v = document.querySelector('[data-testid=gift-stage] video'); return v && v.readyState >= 2 && v.currentTime > 0.2; }", timeout=30000)
    check("Designer preview plays the transparent video", movie.get_attribute("data-mode") == "webm")
    frame = D.locator("[data-testid=svga-frame]")
    before = frame.bounding_box()
    drag(D, D.locator("[data-corner=nw]"), 40, 60)  # in from the top-left corner
    after = frame.bounding_box()
    check("corners resize the video box", after["height"] < before["height"] - 20 and after["width"] < before["width"] - 10,
          (round(before["height"]), round(after["height"])))
    drag(D, D.locator("[data-corner=nw]"), -40, -60)  # and back to the size the owner had
    D.screenshot(path=os.path.join(SHOTS, "designer-video-gift.png"))
    D.get_by_role("button", name=re.compile("^(Save gift|Lưu quà)$")).click()
    D.wait_for_timeout(1500)
    pub = D.get_by_role("button", name=re.compile("^(Publish to Live|Phát hành lên Live)$"))
    if pub.count():
        pub.click()
    expect(D.get_by_role("button", name=re.compile("^(Stop offering|Ngừng bán)$"))).to_be_visible(timeout=15000)
    st, meta = gw(D, "GET", "cosmetics", f"/v1/animations/{vid['id']}")
    check("stored WebM is a few MB, not the 12 Mbit/s original", vid["bytes"] < 4_000_000, vid["bytes"])
    st, mine = gw(D, "GET", "cosmetics", "/v1/designer/gift-effects")
    g = next(x for x in mine["items"] if x["name"]["en"] == "Athena Goddess" and x["status"] == "PUBLISHED")
    check("only one Athena gift (edited in place)", sum(1 for x in mine["items"] if x["name"]["en"] == "Athena Goddess") == 1)
    check("gift published with a video render key", g["render"]["asset"] == vid["key"], g["render"])

    # Files: Range is served (Safari needs it); poster is a PNG.
    vid_id = vid["key"].split("/")[1]
    r = D.request.get(f"{BASE}/api/cosmetics/animations/{vid_id}/file/alpha.mp4", headers={"Range": "bytes=0-1023"})
    check("the MP4 answers a Range request with 206", r.status == 206 and len(r.body()) == 1024, (r.status, r.headers.get("content-range")))
    r = D.request.get(f"{BASE}/api/cosmetics/animations/{vid_id}/file/poster.png")
    check("poster is a PNG", r.status == 200 and r.body()[:4] == b"\x89PNG", r.status)

    # 2) Commerce offers it.
    A = login(b, "adolf.textor@demo.glitch.test")  # host
    A.context.grant_permissions(["camera", "microphone"], origin=BASE)
    B = login(b, "pham.an@demo.glitch.test")  # sender with Flares left
    offered, t0 = None, time.time()
    while time.time() - t0 < 150 and not offered:
        st, gifts = gw(B, "GET", "commerce", "/v1/gifts")
        offered = next((x for x in gifts.get("items", []) if x["sku"] == g["slug"]), None)
        if not offered:
            time.sleep(3)
    check("Commerce offers the video gift", offered is not None, f"{time.time() - t0:.0f}s")

    # 3) Live: viewers on Chrome and as Safari.
    st, mineB = gw(A, "GET", "broadcast", "/v1/me/broadcasts")
    for x in (mineB or {}).get("items", []):
        if x["state"] in ("DRAFT", "STARTING", "LIVE", "RECONNECTING"):
            gw(A, "POST", "broadcast", f"/v1/broadcasts/{x['id']}/end")
    st, bc = gw(A, "POST", "broadcast", "/v1/broadcasts", {"origin_type": "PERSONAL", "title": f"E2E video gift {TAG}", "audience": "PUBLIC",
                                                            "discoverable": False, "orientation": "PORTRAIT", "gifts_enabled": True})
    bid = bc["id"]
    A.goto(BASE + f"/app/live/studio?id={bid}")
    A.get_by_role("button", name=re.compile("Join the stage|Lên sân khấu")).click()
    expect(A.get_by_role("button", name=re.compile("Go live now|Bắt đầu phát"))).to_be_enabled(timeout=30000)
    A.get_by_role("button", name=re.compile("Go live now|Bắt đầu phát")).click()
    expect(A.locator("[data-testid=live-state]")).to_have_attribute("data-state", "LIVE", timeout=120000)

    safari_ctx = b.new_context(user_agent=SAFARI_UA, viewport={"width": 1280, "height": 860})
    S = safari_ctx.new_page()
    S.goto(BASE + "/login")
    S.get_by_role("button", name="Continue with email").click()
    S.fill("#login-email", "vu.thu.phuong@demo.glitch.test")
    S.fill("#login-password", PW)
    S.get_by_role("button", name="Sign in", exact=False).last.click()
    S.wait_for_url(lambda u: "/login" not in u, timeout=60000)
    for V in (D, S):
        V.goto(BASE + f"/app/live/{bid}")
        V.wait_for_function("() => { const v = document.querySelector('[data-testid=live-video]'); return v && v.readyState >= 2; }", timeout=60000)
        V.get_by_role("button", name=re.compile("Tap to unmute|Chạm để bật tiếng")).click()
    gw(B, "POST", "commerce", "/v1/wallet/daily-grant")
    st, rc = gw(B, "POST", "commerce", f"/v1/broadcasts/{bid}/gifts", {"gift_id": offered["id"], "quantity": 1}, {"Idempotency-Key": f"vid-{TAG}"})
    skip_view = st == 409 and (rc or {}).get("error") == "insufficient_credits"
    if skip_view:
        print("SKIP viewer playback: no demo account has 99 Flares left today (daily grant used)")
    else:
        check("gift sent", st == 201, (st, rc))
    if not skip_view:
        play_checks(D, S)
    gw(A, "POST", "broadcast", f"/v1/broadcasts/{bid}/end")
    b.close()


if bid:
    out = subprocess.run(["uv", "run", "--no-project", "python", os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "..", "load", "cleanup.py"), "E2E video gift"],
                         capture_output=True, text=True)
    left = subprocess.run(["docker", "exec", "glitch-postgres", "psql", "-U", "glitch", "-d", "glitch", "-tAc",
                           f"SELECT count(*) FROM broadcast.broadcasts WHERE id = '{bid}'"], capture_output=True, text=True).stdout.strip()
    check("test broadcast deleted", left == "0", (out.stdout.strip(), left))

failed = [n for n, ok in results if not ok]
print(f"\n{len(results) - len(failed)}/{len(results)} passed")
if failed:
    print("failed:", failed)
