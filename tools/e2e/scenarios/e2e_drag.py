import os
from pathlib import Path

from playwright.sync_api import sync_playwright

EXE = str(Path.home() / "AppData/Local/ms-playwright/chromium-1248/chrome-win64/chrome.exe")
URL = "http://localhost:3000/app/communities/hoi-deploy-khong-ngu-vinh/manage"
OUT = Path("tools/e2e/scenarios/out/after")
OUT.mkdir(parents=True, exist_ok=True)


def names(pg, n):
    return pg.locator("ul").nth(n).locator("li span.font-medium").all_inner_texts()


with sync_playwright() as p:
    b = p.chromium.launch(headless=True, executable_path=EXE)
    pg = b.new_page(viewport={"width": 1400, "height": 1000})
    errors = []
    pg.on("response", lambda r: ("/channels" in r.url and r.request.method != "GET" or r.url.endswith("/channels")) and print("  net", r.request.method, r.status, r.url.split("/api/")[-1][:90]))
    pg.on("pageerror", lambda e: errors.append(str(e)))
    pg.goto("http://localhost:3000/login")
    pg.get_by_role("button", name="Continue with email").click()
    pg.fill("#login-email", "pham.an@demo.glitch.test")
    pg.fill("#login-password", os.environ["WS_PASSWORD"])
    pg.locator("form").get_by_role("button", name="Sign in", exact=False).last.click()
    pg.wait_for_url(lambda u: "/login" not in u, timeout=30000)
    pg.goto(URL)
    pg.wait_for_selector("button[aria-label^='Drag to reorder']", timeout=30000)
    pg.add_style_tag(content="nextjs-portal{display:none!important}")
    pg.wait_for_timeout(800)
    # find first group with >= 3 channels
    groups = pg.locator("ul:has(button[aria-label^='Drag to reorder'])")
    gi = next(i for i in range(groups.count()) if groups.nth(i).locator("li").count() >= 3)
    g = groups.nth(gi)
    before = g.locator("li span.font-medium").all_inner_texts()
    print("group", gi, "before:", before)
    first = g.locator("button[aria-label^='Drag to reorder']").nth(0).bounding_box()
    last = g.locator("li").nth(2).bounding_box()
    pg.mouse.move(first["x"] + first["width"] / 2, first["y"] + first["height"] / 2)
    pg.mouse.down()
    steps = 20
    ty = last["y"] + last["height"] - 6
    for k in range(1, steps + 1):
        pg.mouse.move(first["x"] + 10, first["y"] + (ty - first["y"]) * k / steps)
        pg.wait_for_timeout(25)
    pg.screenshot(path=str(OUT / "drag-mid.png"))
    pg.mouse.up()
    pg.wait_for_timeout(1500)
    after = g.locator("li span.font-medium").all_inner_texts()
    print("after drop:", after)
    print("notice:", pg.locator("p.rounded-lg").first.inner_text() if pg.locator("p.rounded-lg").count() else None)
    pg.reload()
    pg.wait_for_selector("button[aria-label^='Drag to reorder']", timeout=30000)
    pg.wait_for_timeout(1000)
    g = pg.locator("ul:has(button[aria-label^='Drag to reorder'])").nth(gi)
    persisted = g.locator("li span.font-medium").all_inner_texts()
    print("after reload:", persisted)
    # keyboard: move the moved one back up with ArrowUp twice
    pg.add_style_tag(content="nextjs-portal{display:none!important}")
    moved = before[0]
    h = g.locator(f"button[aria-label^='Drag to reorder {moved}.']")
    for _ in range(2):
        h.focus()
        print("  focused:", pg.evaluate("document.activeElement && document.activeElement.getAttribute('aria-label')"))
        pg.keyboard.press("ArrowUp")
        pg.wait_for_timeout(1200)
        print("  notice:", pg.locator("p.rounded-lg").first.inner_text() if pg.locator("p.rounded-lg").count() else None, g.locator("li span.font-medium").all_inner_texts()[::3])
    pg.reload()
    pg.wait_for_selector("button[aria-label^='Drag to reorder']", timeout=30000)
    pg.wait_for_timeout(1000)
    g = pg.locator("ul:has(button[aria-label^='Drag to reorder'])").nth(gi)
    print("after keyboard back:", g.locator("li span.font-medium").all_inner_texts())
    pg.screenshot(path=str(OUT / "drag-final.png"))
    print("page errors:", errors)
    b.close()
