import os, re, time
from pathlib import Path
from playwright.sync_api import sync_playwright
EXE = str(sorted((Path.home() / "AppData/Local/ms-playwright").glob("chromium-*/chrome-win64/chrome.exe"))[-1])
BASE = "http://localhost:3000"
SP = os.path.dirname(os.path.abspath(__file__)) + "/"
OUT = "tools/e2e/scenarios/out/designer/"
with sync_playwright() as p:
    b = p.chromium.launch(headless=True, executable_path=EXE)
    pg = b.new_page(viewport={"width": 1600, "height": 1000})
    errs = []; pg.on("pageerror", lambda e: errs.append(str(e)))
    pg.goto(BASE + "/login"); pg.get_by_role("button", name="Continue with email").click()
    pg.fill("#login-email", "ly.kim.hanh@demo.glitch.test"); pg.fill("#login-password", os.environ["WS_PASSWORD"])
    pg.locator("form").get_by_role("button", name="Sign in", exact=False).last.click(); pg.wait_for_url(lambda u: "/login" not in u, timeout=30000)
    pg.goto(BASE + "/app/designer"); pg.wait_for_load_state("networkidle"); pg.add_style_tag(content="nextjs-portal{display:none!important}")
    pg.get_by_role("tab", name=re.compile("Asset library|Thư viện asset")).click(); pg.wait_for_timeout(500)
    t0 = time.time()
    pg.locator("input[type=file][accept^='.zip']").set_input_files(SP + "fx_fantasy_spell_effects.zip")
    pg.wait_for_selector(r"text=/sheets found|Tìm thấy \d+ sheet/", timeout=60000)
    found = pg.get_by_text(re.compile(r"sheets found|Tìm thấy \d+ sheet")).first.inner_text()
    print("discovery:", found, f"({round(time.time()-t0,1)}s)")
    cnt = pg.get_by_text(re.compile(r"effects selected|hiệu ứng ·")).first.inner_text()
    print("selection:", cnt)
    groups = pg.locator("details summary").count()
    print("groups:", groups)
    pg.locator("details").first.evaluate("d => d.open = true")
    pg.wait_for_timeout(300)
    pg.screenshot(path=OUT + "zip-discovery.png")
    pg.get_by_role("button", name=re.compile(r"Import \d+ sheets|Nhập \d+ sheet")).click()
    t1 = time.time()
    pg.wait_for_function(r"() => { const m = document.body.innerText.match(/(?:Xong )?(\d+)\/(\d+)(?: done)? ·/); return m && m[1] === m[2]; }", timeout=600000)
    prog = pg.get_by_text(re.compile(r"done ·|Xong \d+")).first.inner_text()
    print("import:", prog, f"({round(time.time()-t1,1)}s)")
    fails = pg.locator("ul.text-glitch-danger li").all_inner_texts()[:8]
    print("failures:", fails)
    pg.wait_for_timeout(1500)
    pg.screenshot(path=OUT + "zip-imported.png")
    r = pg.request.get(BASE + "/api/gw/cosmetics/v1/designer/assets?family=lightning&limit=100")
    items = r.json()["items"]
    print("lightning assets in library:", len(items), [a["name"] for a in items[:5]], items[0]["frame_w"], items[0]["frame_count"], items[0]["width"], items[0]["height"])
    print("errors:", errs[:3])
    b.close()
