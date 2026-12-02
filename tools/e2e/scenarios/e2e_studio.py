import os, re, time
from pathlib import Path
from playwright.sync_api import sync_playwright
EXE = str(sorted((Path.home() / "AppData/Local/ms-playwright").glob("chromium-*/chrome-win64/chrome.exe"))[-1])
BASE = "http://localhost:3000"
OUT = "tools/e2e/scenarios/out/designer/"
STAMP = time.strftime("%H%M%S")
res = []
def check(n, ok, x=""):
    res.append(ok); print(("PASS " if ok else "FAIL ") + n + (f"  {x}" if x else ""), flush=True)
with sync_playwright() as p:
    b = p.chromium.launch(headless=True, executable_path=EXE)
    pg = b.new_page(viewport={"width": 1720, "height": 1080})
    errs = []; pg.on("pageerror", lambda e: errs.append(str(e)))
    pg.goto(BASE + "/login"); pg.get_by_role("button", name="Continue with email").click()
    pg.fill("#login-email", "ly.kim.hanh@demo.glitch.test"); pg.fill("#login-password", os.environ["WS_PASSWORD"])
    pg.locator("form").get_by_role("button", name="Sign in", exact=False).last.click(); pg.wait_for_url(lambda u: "/login" not in u, timeout=30000)
    pg.goto(BASE + "/app/designer"); pg.wait_for_load_state("networkidle"); pg.add_style_tag(content="nextjs-portal{display:none!important}")
    pg.wait_for_timeout(1500)
    rail = pg.get_by_role("complementary", name=re.compile("^(Animations|Hoạt hoạ)$"))
    insp = pg.get_by_role("complementary", name=re.compile("Pack settings|Cài đặt gói"))
    stage = pg.get_by_role("region", name=re.compile("^(Sample profile|Profile mẫu)$")).locator("div.touch-none")
    avatar = stage.locator("div.relative.inline-flex").first
    card = stage.locator("div.mx-auto > div").first
    plate = stage.locator("p.font-display.text-2xl").first
    msg = stage.get_by_text(re.compile("Check out my new look|Xem những trang trí")).first
    ent = stage.get_by_text(re.compile("just arrived|vừa xuất hiện")).first
    def rail_tab(rx):
        rail.get_by_role("tab", name=rx).click(); pg.wait_for_timeout(300)
    def asset(q):
        rail.get_by_placeholder(re.compile("Search assets|Tìm asset")).fill(q); pg.wait_for_timeout(1100)
        return rail.locator("li[draggable=true]").first
    def sublayers(): return insp.locator("ul.ml-5 li").count()
    def ws(): return pg.request.get(BASE + "/api/gw/cosmetics/v1/designer/workspace").json()
    rail_tab(re.compile("Animations|Hoạt hoạ"))
    for q in ("Halo Crown", "Sunbloom", "Martyrdom"):
        asset(q).drag_to(avatar); pg.wait_for_timeout(400)
    check("3rd animation on the avatar becomes an extra layer", sublayers() == 1, f"{sublayers()}")
    asset("Bluewatersplash").drag_to(msg); pg.wait_for_timeout(300)
    asset("Heavenlystrike").drag_to(ent); pg.wait_for_timeout(300)
    asset("Fluid").drag_to(plate); pg.wait_for_timeout(300)
    check("animation on the nameplate is a free layer", sublayers() == 2)
    # Drag the nameplate layer far right (beyond the band) with its A handle.
    h = stage.locator("[data-handle=a]").first
    hb = h.bounding_box(); pb = plate.bounding_box()
    pg.mouse.move(hb["x"] + hb["width"] / 2, hb["y"] + hb["height"] / 2); pg.mouse.down()
    pg.mouse.move(pb["x"] + pb["width"] * 1.05, hb["y"] + hb["height"] / 2, steps=8); pg.mouse.up(); pg.wait_for_timeout(300)
    xs = float(insp.locator("input[type=range]").nth(0).input_value())
    check("nameplate layer moves past the old 50% lock", xs > 0.9, f"x={xs}")
    # Shapes: glow inside the card, rays outside it.
    rail_tab(re.compile("Light & shapes|Ánh sáng & hình"))
    tiles = rail.locator("li[draggable=true]")
    cb = card.bounding_box()
    tiles.nth(0).drag_to(card, target_position={"x": cb["width"] * 0.7, "y": 40}); pg.wait_for_timeout(300)
    sb = stage.bounding_box()
    tiles.nth(1).drag_to(stage, target_position={"x": cb["x"] - sb["x"] - 30, "y": cb["y"] - sb["y"] + 30}); pg.wait_for_timeout(300)
    check("glow + rays added (inside and outside the card)", sublayers() == 4, f"{sublayers()}")
    # Palette for the nameplate.
    rail_tab(re.compile("Nameplate colours|Màu bảng tên"))
    rail.get_by_role("button", name=re.compile("Sunset|Hoàng hôn")).click(); pg.wait_for_timeout(300)
    check("palette paints the nameplate (gradient + shine layers)", sublayers() == 6, f"{sublayers()}")
    # Motion on the glow: select it from the list, enable A→B, drag B.
    insp.locator("ul.ml-5 li button").filter(has_text=re.compile("^.*(Glow|Quầng sáng)")).first.click(); pg.wait_for_timeout(200)
    insp.get_by_label(re.compile("Move from A to B|Di chuyển từ A sang B")).check(); pg.wait_for_timeout(300)
    stage.scroll_into_view_if_needed(); pg.wait_for_timeout(200)
    cb = card.bounding_box()
    hb = stage.locator("[data-handle=b]").first.bounding_box()
    pg.mouse.move(hb["x"] + 12, hb["y"] + 12); pg.mouse.down(); pg.mouse.move(cb["x"] + 40, cb["y"] + cb["height"] - 40, steps=8); pg.mouse.up(); pg.wait_for_timeout(300)
    pg.screenshot(path=OUT + "studio.png")
    # Delete + undo.
    before = sublayers()
    pg.keyboard.press("Delete"); pg.wait_for_timeout(200)
    after = sublayers()
    pg.keyboard.press("Control+z"); pg.wait_for_timeout(200)
    check("Delete removes the selected layer, Ctrl+Z brings it back", after == before - 1 and sublayers() == before, f"{before}->{after}->{sublayers()}")
    # Message main animation can now go far from the text.
    stage.scroll_into_view_if_needed(); pg.wait_for_timeout(200)
    mb = msg.bounding_box()
    pg.mouse.move(mb["x"] + 20, mb["y"] + mb["height"] / 2); pg.mouse.down(); pg.mouse.move(mb["x"] + mb["width"] + 60, mb["y"] - 20, steps=8); pg.mouse.up(); pg.wait_for_timeout(300)
    # Save.
    pg.fill("#cp-en", f"Eclipse Studio {STAMP}"); pg.fill("#cp-vi", f"Nhật thực {STAMP}")
    pg.select_option("#cp-col", "__new"); pg.fill("#cp-amount", "269000"); pg.select_option("#cp-cur", "VND")
    insp.get_by_role("button", name=re.compile("^(Save pack|Lưu gói)$")).click()
    pg.wait_for_selector("text=/Pack saved|Đã lưu gói/", timeout=30000)
    w = ws()
    pack = next((s for s in w["sets"] if s["name"]["en"] == f"Eclipse Studio {STAMP}"), None)
    items = {i["slug"]: i for i in w["items"]}
    check("saved as one pack (7 parts), 269.000 VND", pack is not None and pack["price"] == {"amount_minor": 269000, "currency": "VND"} and len(pack["slots"]) == 7, str(pack and (len(pack["slots"]), pack["price"])))
    frame = items[pack["slots"]["profile.frame"]]["render"]
    rays = next((l for l in frame.get("scene", []) if l["type"] == "rays"), None)
    check("rays saved outside the card (x < 0)", rays is not None and rays["x"] < 0, str(rays and rays["x"]))
    eff = items[pack["slots"]["profile.effect"]]["render"]
    glow = next((l for l in eff.get("scene", []) if l["type"] == "glow"), None)
    check("glow keeps its A→B motion", glow is not None and glow.get("motion") and glow["motion"]["to"][1] > 0.6, str(glow and glow.get("motion")))
    np = items[pack["slots"]["nameplate.base"]]["render"]
    check("nameplate is scene-only (gradient, shine, free sprite)", np.get("asset", "") == "" and len(np["scene"]) == 3, str([l["type"] for l in np.get("scene", [])]))
    mf = items[pack["slots"]["message.first"]]["render"]
    check("first-message offset goes beyond the old limit", abs(mf["offset"][0]) > 0.5, str(mf.get("offset")))
    print("errors:", errs[:3]); print(f"{sum(res)}/{len(res)} passed")
    b.close()
