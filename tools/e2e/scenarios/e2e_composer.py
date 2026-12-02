import os, re, time
from pathlib import Path
from playwright.sync_api import sync_playwright
EXE = str(sorted((Path.home() / "AppData/Local/ms-playwright").glob("chromium-*/chrome-win64/chrome.exe"))[-1])
BASE = "http://localhost:3000"
OUT = "tools/e2e/scenarios/out/designer/"
STAMP = time.strftime("%H%M%S")
SP_DEBUG = os.path.dirname(os.path.abspath(__file__)) + "/composer-debug.png"
res = []
def check(n, ok, x=""):
    res.append(ok); print(("PASS " if ok else "FAIL ") + n + (f"  {x}" if x else ""), flush=True)
with sync_playwright() as p:
    b = p.chromium.launch(headless=True, executable_path=EXE)
    pg = b.new_page(viewport={"width": 1680, "height": 1050})
    errs = []; pg.on("pageerror", lambda e: errs.append(str(e)))
    pg.goto(BASE + "/login"); pg.get_by_role("button", name="Continue with email").click()
    pg.fill("#login-email", "ly.kim.hanh@demo.glitch.test"); pg.fill("#login-password", os.environ["WS_PASSWORD"])
    pg.locator("form").get_by_role("button", name="Sign in", exact=False).last.click(); pg.wait_for_url(lambda u: "/login" not in u, timeout=30000)
    pg.goto(BASE + "/app/designer"); pg.wait_for_load_state("networkidle"); pg.add_style_tag(content="nextjs-portal{display:none!important}")
    pg.wait_for_timeout(1500)
    stage = pg.get_by_role("region", name=re.compile("^(Sample profile|Profile mẫu)$")).locator("div.touch-none")
    rail = pg.get_by_role("complementary", name=re.compile("^(Animations|Hoạt hoạ)$"))
    def tile(q):
        rail.get_by_placeholder(re.compile("Search assets|Tìm asset")).fill(q)
        pg.wait_for_timeout(1200)
        return rail.locator("li[draggable=true]").first
    def drop(q, target, pos=None):
        t = tile(q)
        print("  tiles for", q, rail.locator("li[draggable=true]").count(), "target visible:", target.count() and target.is_visible(), flush=True)
        if rail.locator("li[draggable=true]").count() == 0:
            pg.screenshot(path=SP_DEBUG); raise SystemExit("no tile")
        t.drag_to(target, target_position=pos) if pos else t.drag_to(target)
        pg.wait_for_timeout(500)
    # Zones
    avatar = stage.locator("div.relative.inline-flex").first
    card = stage.locator("div").filter(has=avatar).first
    drop("Halo Crown", avatar)
    layers = lambda: pg.get_by_role("complementary", name=re.compile("Pack settings|Cài đặt gói")).locator("li span.bg-glitch-success").count()
    check("drop on the avatar attaches the avatar frame", layers() == 1)
    bb = stage.bounding_box()
    # Card background, upper right of the banner
    cardbox = stage.locator("div.mx-auto > div").first.bounding_box()
    drop("Sunbloom", stage.locator("div.mx-auto > div").first, {"x": cardbox["width"] * 0.78, "y": 60})
    check("drop on the card background attaches the profile effect", layers() == 2)
    off = [pg.locator("input[type=range]").nth(i).input_value() for i in (0, 1)]
    check("drop point sets the effect position", float(off[0]) > 0.15 and float(off[1]) < -0.3, str(off))
    name_el = stage.locator("p.font-display.text-2xl").first
    drop("Radial Bluenoise", name_el)
    drop("Heavenlystrike", stage.get_by_text(re.compile("Check out my new look|Xem những trang trí")).first)
    drop("Martyrdom", stage.get_by_text(re.compile("just arrived|vừa xuất hiện")).first)
    check("five layers attached (avatar, card, name, message, entrance)", layers() == 5, str(layers()))
    pg.screenshot(path=OUT + "composer.png")
    # Manual adjust: select the avatar layer and drag on the avatar.
    abox = avatar.bounding_box()
    pg.mouse.move(abox["x"] + abox["width"] / 2, abox["y"] + abox["height"] / 2)
    pg.mouse.down(); pg.mouse.move(abox["x"] + abox["width"] / 2 + 20, abox["y"] + abox["height"] / 2 - 25, steps=5); pg.mouse.up()
    pg.wait_for_timeout(300)
    title = pg.get_by_text(re.compile("^(Layer|Lớp): ")).first.inner_text()
    ox = pg.locator("input[type=range]").nth(0).input_value(); oy = pg.locator("input[type=range]").nth(1).input_value()
    check("dragging on the avatar moves its layer by hand", re.search("Khung avatar|Avatar frame", title) is not None and float(ox) > 0 and float(oy) < 0, f"{title} {ox},{oy}")
    # Pack settings and save.
    pg.fill("#cp-en", f"Celestial Choir {STAMP}"); pg.fill("#cp-vi", f"Thánh ca {STAMP}")
    pg.select_option("#cp-col", "__new")
    pg.fill("#cp-amount", "4.99")
    pg.get_by_role("button", name=re.compile("^(Save pack|Lưu gói)$")).click()
    pg.wait_for_selector("text=/Pack saved|Đã lưu gói/", timeout=30000)
    ws = pg.request.get(BASE + "/api/gw/cosmetics/v1/designer/workspace").json()
    pack = next((s for s in ws["sets"] if s["name"]["en"] == f"Celestial Choir {STAMP}"), None)
    check("saved as ONE pack with every layer and the price", pack is not None and len(pack["slots"]) == 5 and pack["price"] == {"amount_minor": 499, "currency": "USD"}, str(pack and (pack["slots"].keys(), pack["price"])))
    items = {i["slug"]: i for i in ws["items"]}
    pe = items[pack["slots"]["profile.effect"]]["render"]
    check("profile effect keeps the drop position", pe.get("offset", [0, 0])[0] > 0.15, str(pe.get("offset")))
    fr = items[pack["slots"]["avatar.frame"]]["render"]
    check("avatar frame keeps the hand adjustment", fr.get("offset", [0, 0])[1] < 0, str(fr.get("offset")))
    # Reopen the pack: layers come back.
    pg.get_by_role("button", name=re.compile("^(New pack|Gói mới)$")).click(); pg.wait_for_timeout(300)
    check("new pack clears the stage", layers() == 0)
    pg.select_option("select[aria-label='Open a pack…'], select[aria-label='Mở một gói…']", pack["slug"])
    pg.wait_for_timeout(800)
    check("opening the pack restores its five layers", layers() == 5, str(layers()))
    pg.screenshot(path=OUT + "composer-reopened.png")
    print("errors:", errs[:3]); print(f"{sum(res)}/{len(res)} passed")
    b.close()
