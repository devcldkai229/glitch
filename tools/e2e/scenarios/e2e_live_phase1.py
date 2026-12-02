"""E2E GLITCH Live phase 1 (GL-ADR-044): Live Discovery and the adaptive watch page
on real broadcasts: a vertical live with a cohost (multi-host, topic gaming.rpg) and
a horizontal screen-share live (topic entertainment.music). Viewer V explores
Discovery (featured, categories, thumbnails grabbed by Broadcast, one preview at
most), watches both lives (shape, info, duration, theater, next), and the Glints
Live tab opens Discovery. Test broadcasts are removed afterwards."""
import os
import re
import subprocess
import time
import uuid

from playwright.sync_api import expect, sync_playwright

exec(open(os.path.join(os.path.dirname(__file__), "e2e_glints.py"), encoding="utf-8").read().split("tmp = Path(")[0])
SHOTS = os.path.join(os.path.dirname(__file__), "live-phase1")
os.makedirs(SHOTS, exist_ok=True)
TAG = uuid.uuid4().hex[:5]
PREFIX = "E2E disc"
PSQL = ["docker", "exec", "glitch-postgres", "psql", "-U", "glitch", "-d", "glitch", "-tAc"]


def sql(q):
    return subprocess.run(PSQL + [q], capture_output=True, text=True).stdout.strip()


def end_mine(pg):
    st, mine = gw(pg, "GET", "broadcast", "/v1/me/broadcasts")
    for x in (mine or {}).get("items", []):
        if x["state"] in ("DRAFT", "STARTING", "LIVE", "RECONNECTING"):
            gw(pg, "POST", "broadcast", f"/v1/broadcasts/{x['id']}/end")


def create(pg, title, orientation, topic):
    end_mine(pg)
    st, bc = gw(pg, "POST", "broadcast", "/v1/broadcasts", {"origin_type": "PERSONAL", "title": title, "audience": "PUBLIC",
                                                             "discoverable": True, "orientation": orientation, "topic_key": topic})
    assert st in (200, 201), (st, bc)
    return bc


def seat_and_start(pg, bid, screen=False):
    pg.goto(BASE + f"/app/live/studio?id={bid}")
    name = re.compile("Share screen|Chia sẻ màn hình") if screen else re.compile("Join the stage|Lên sân khấu")
    pg.get_by_role("button", name=name).first.click()
    go = pg.get_by_role("button", name=re.compile("Go live now|Bắt đầu phát"))
    expect(go).to_be_enabled(timeout=60000)
    go.click()
    expect(pg.locator("[data-testid=live-state]")).to_have_attribute("data-state", "LIVE", timeout=120000)


with sync_playwright() as p:
    b = p.chromium.launch(headless=True, executable_path=EXE, args=[
        "--use-fake-device-for-media-stream", "--use-fake-ui-for-media-stream",
        "--auto-select-desktop-capture-source=Entire screen", "--autoplay-policy=no-user-gesture-required"])
    H1 = login(b, "adolf.textor@demo.glitch.test")
    C = login(b, "pham.an@demo.glitch.test")
    H2 = login(b, "vu.thu.phuong@demo.glitch.test")
    V = login(b, "nguyen.my.tam@demo.glitch.test")
    for pg in (H1, C, H2):
        pg.context.grant_permissions(["camera", "microphone"], origin=BASE)
    V.set_viewport_size({"width": 1600, "height": 950})

    # 0. Topic validation at the API.
    st, _ = gw(H1, "POST", "broadcast", "/v1/broadcasts", {"origin_type": "PERSONAL", "title": "x", "audience": "PUBLIC", "topic_key": "Bad Topic"})
    check("a non-taxonomy topic is refused", st == 400, st)

    # 1. Vertical live with a cohost (multi-host).
    port = create(H1, f"{PREFIX} doc {TAG}", "PORTRAIT", "gaming.rpg")
    st, me_c = gw(C, "GET", "identity", "/me")
    st, _ = gw(H1, "POST", "broadcast", f"/v1/broadcasts/{port['id']}/cohosts", {"user_id": me_c["id"]})
    check("host invites a cohost", st in (200, 201, 204), st)
    st, _ = gw(C, "POST", "broadcast", f"/v1/broadcasts/{port['id']}/cohost-invitation", {"accept": True})
    check("cohost accepts", st in (200, 201, 204), st)
    seat_and_start(H1, port["id"])
    C.goto(BASE + f"/app/live/studio?id={port['id']}")
    C.get_by_role("button", name=re.compile("Join the stage|Lên sân khấu")).first.click()
    C.wait_for_timeout(4000)

    # 2. Horizontal screen-share live.
    land = create(H2, f"{PREFIX} ngang {TAG}", "LANDSCAPE", "entertainment.music")
    seat_and_start(H2, land["id"], screen=True)

    # 3. Broadcast grabs discovery thumbnails (every ~30 s).
    deadline = time.time() + 90
    thumbs = {}
    while time.time() < deadline:
        st, lv = gw(V, "GET", "broadcast", "/v1/broadcasts/live?limit=50")
        thumbs = {x["id"]: x.get("thumbnail_at") for x in lv["items"] if x["id"] in (port["id"], land["id"])}
        if len(thumbs) == 2 and all(thumbs.values()):
            break
        V.wait_for_timeout(5000)
    check("both lives get a real thumbnail", len(thumbs) == 2 and all(thumbs.values()), thumbs)
    st, detail = gw(V, "GET", "broadcast", f"/v1/broadcasts/{port['id']}")
    check("viewers see the topic and the cohost count", detail.get("topic_key") == "gaming.rpg" and detail.get("cohosts", 0) >= 1,
          (detail.get("topic_key"), detail.get("cohosts")))
    r = V.request.get(BASE + f"/api/live/thumbnail/{port['id']}")
    check("thumbnail is a JPEG through the BFF", r.status == 200 and r.headers.get("content-type") == "image/jpeg" and r.body()[:2] == b"\xff\xd8",
          (r.status, r.headers.get("content-type")))
    st_other = V.request.get(BASE + "/api/live/thumbnail/00000000-0000-7000-8000-000000000000").status
    check("unknown thumbnail is 404", st_other == 404, st_other)

    # 4. Live Discovery.
    V.goto(BASE + "/app/live")
    expect(V.locator("[data-testid=live-featured]")).to_be_visible(timeout=20000)
    check("category bar", V.locator("[data-testid=live-category]").count() >= 10)
    check("trending section", V.locator("[data-testid=live-section-trending]").count() == 1)
    V.wait_for_timeout(6000)
    videos = V.locator("video").count()
    check("at most one media preview on the page", videos <= 1, videos)
    loaded = V.evaluate("() => [...document.querySelectorAll('[data-testid=live-thumb]')].filter(i => i.complete && i.naturalWidth > 0).length")
    check("cards show real thumbnails", loaded >= 2, loaded)
    V.screenshot(path=os.path.join(SHOTS, "discover-1600.png"))
    V.screenshot(path=os.path.join(SHOTS, "discover-full.png"), full_page=False)
    V.locator("[data-testid=live-category][data-category=gaming]").click()
    grid = V.locator("[data-testid=live-category-grid]")
    expect(grid).to_contain_text(f"doc {TAG}", timeout=10000)
    check("gaming has the rpg live, not the music live", f"ngang {TAG}" not in grid.inner_text())
    V.get_by_role("button", name=re.compile("^(RPG|Game nhập vai|RPG games|Nhập vai)", re.I)).first.click() if V.get_by_role("button", name=re.compile("RPG|nhập vai", re.I)).count() else None
    V.locator("[data-testid=live-category][data-category=music]").click()
    expect(V.locator("[data-testid=live-category-grid]")).to_contain_text(f"ngang {TAG}", timeout=10000)
    sb = V.locator("[data-testid=live-sidebar]")
    w0 = sb.bounding_box()["width"]
    V.locator("[data-testid=live-sidebar-toggle]").click()
    V.wait_for_timeout(400)
    w1 = sb.bounding_box()["width"]
    check("sidebar collapses to a rail", w1 < w0 / 2, (w0, w1))
    V.locator("[data-testid=live-sidebar-toggle]").click()
    V.locator("[data-testid=live-category][data-category=for-you]").click()

    # 5. Watch the vertical live.
    V.goto(BASE + f"/app/live/{port['id']}")
    frame = V.locator("[data-testid=live-frame]")
    expect(frame).to_have_attribute("data-orientation", "PORTRAIT", timeout=30000)
    V.wait_for_function("() => { const v = document.querySelector('[data-testid=live-video]'); return v && v.readyState >= 2; }", timeout=60000)
    fb = frame.bounding_box()
    check("vertical stage keeps 9:16", abs(fb["width"] / fb["height"] - 9 / 16) < 0.03, (round(fb["width"]), round(fb["height"])))
    center = V.locator("[data-testid=live-center]").bounding_box()
    chat = V.locator("[data-testid=live-chat-lines]").bounding_box()
    check("no gap between stage area and chat", chat["x"] - (center["x"] + center["width"]) <= 24, round(chat["x"] - (center["x"] + center["width"])))
    info = V.locator("[data-testid=live-info]")
    check("streamer info: topic, viewers, duration", info.locator("[data-testid=live-topic]").count() == 1 and info.locator("[data-testid=live-viewers]").count() == 1)
    d0 = V.locator("[data-testid=live-duration]").inner_text()
    V.wait_for_timeout(2100)
    d1 = V.locator("[data-testid=live-duration]").inner_text()
    check("duration ticks", d0 != d1, (d0, d1))
    check("multi-host label", re.search(r"2 host", info.inner_text()) is not None, info.inner_text()[-80:])
    check("picture-in-picture control", V.locator("[data-testid=live-pip]").count() == 1)
    V.screenshot(path=os.path.join(SHOTS, "watch-portrait.png"))
    V.locator("[data-testid=live-theater]").click()
    V.wait_for_timeout(300)
    check("theater mode drops the sidebar", V.locator("[data-testid=live-sidebar]").count() == 0)
    V.screenshot(path=os.path.join(SHOTS, "watch-portrait-theater.png"))
    V.locator("[data-testid=live-theater]").click()
    nxt = V.locator("[data-testid=live-next]")
    prv = V.locator("[data-testid=live-prev]")
    target = None
    if nxt.is_enabled():
        nxt.click()
        target = "next"
    elif prv.is_enabled():
        prv.click()
        target = "prev"
    V.wait_for_url(re.compile(r"/app/live/(?!" + port["id"] + r")[0-9a-f-]{36}$"), timeout=15000)
    check("previous / next live switches", target is not None, target)

    # 6. Watch the horizontal screen share.
    V.goto(BASE + f"/app/live/{land['id']}")
    frame = V.locator("[data-testid=live-frame]")
    expect(frame).to_have_attribute("data-orientation", "LANDSCAPE", timeout=30000)
    V.wait_for_function("() => { const v = document.querySelector('[data-testid=live-video]'); return v && v.readyState >= 2; }", timeout=60000)
    fb = frame.bounding_box()
    check("horizontal stage keeps 16:9 and is large", abs(fb["width"] / fb["height"] - 16 / 9) < 0.03 and fb["width"] > 700, (round(fb["width"]), round(fb["height"])))
    fit = V.evaluate("() => getComputedStyle(document.querySelector('[data-testid=live-video]')).objectFit")
    check("a horizontal / screen live is never cropped", fit == "contain", fit)
    check("no gifts on a horizontal live", V.locator("[data-testid=gift-toggle]").count() == 0)
    V.screenshot(path=os.path.join(SHOTS, "watch-landscape-screen.png"))

    # 7. Glints Live tab opens Discovery, joins no room.
    V.goto(BASE + "/app/glints")
    V.locator("[data-testid=flow-tabs]:visible").get_by_role("radio", name=re.compile("Live", re.I)).click()
    expect(V.locator("[data-testid=glints-live-discovery]")).to_be_visible(timeout=15000)
    V.wait_for_timeout(1500)
    check("Glints Live shows Discovery, not a live room", V.locator("[data-testid=live-frame]").count() == 0 and V.locator("[data-testid=live-featured]").count() == 1)
    V.screenshot(path=os.path.join(SHOTS, "glints-live-tab.png"))

    # 8. Mobile.
    M = b.new_context(viewport={"width": 390, "height": 844}, is_mobile=True, has_touch=True, storage_state=V.context.storage_state()).new_page()
    M.goto(BASE + "/app/live")
    expect(M.locator("[data-testid=live-featured]")).to_be_visible(timeout=20000)
    check("mobile: no horizontal scroll", not M.evaluate("document.documentElement.scrollWidth > innerWidth"))
    M.screenshot(path=os.path.join(SHOTS, "discover-mobile.png"))
    M.goto(BASE + f"/app/live/{port['id']}")
    expect(M.locator("[data-testid=live-frame]")).to_be_visible(timeout=30000)
    M.wait_for_timeout(2000)
    M.screenshot(path=os.path.join(SHOTS, "watch-mobile.png"))

    gw(H1, "POST", "broadcast", f"/v1/broadcasts/{port['id']}/end")
    gw(H2, "POST", "broadcast", f"/v1/broadcasts/{land['id']}/end")
    b.close()

out = subprocess.run(["uv", "run", "--no-project", "python", os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "..", "load", "cleanup.py"), PREFIX], capture_output=True, text=True)
check("test broadcasts deleted", sql(f"SELECT count(*) FROM broadcast.broadcasts WHERE title LIKE '{PREFIX}%'") == "0", out.stdout.strip()[-120:])
failed = [n for n, ok in results if not ok]
print(f"\n{len(results) - len(failed)}/{len(results)} passed")
if failed:
    print("failed:", failed)
