import os
from pathlib import Path

from playwright.sync_api import sync_playwright

EXE = str(Path.home() / "AppData/Local/ms-playwright/chromium-1248/chrome-win64/chrome.exe")
URL = "http://localhost:3000/app/communities/hoi-deploy-khong-ngu-vinh/manage"
OUT = Path("tools/e2e/scenarios/out/after")
H = "button[aria-label^='Drag to reorder']"


def flat(pg):
    return pg.evaluate("""() => [...document.querySelector('ul:has(button[aria-label^="Drag to reorder"])').children]
      .map(li => li.querySelector('span.font-medium')?.innerText ?? ('[' + li.innerText.trim() + ']')).slice(0, 12)""")


def sidebar(pg):
    return pg.evaluate("""() => [...document.querySelectorAll('nav a[href*="/channels/"], aside a[href*="/channels/"]')]
      .map(a => a.innerText.trim().split('\\n')[0]).slice(0, 8)""")


def drag(pg, name, target_name, below=False):
    src = pg.locator(f"{H}[aria-label^='Drag to reorder {name}.']").bounding_box()
    dst = pg.locator("ul li", has=pg.locator(f"span.font-medium:text-is('{target_name}')")).first.bounding_box()
    pg.mouse.move(src["x"] + src["width"] / 2, src["y"] + src["height"] / 2)
    pg.mouse.down()
    ty = dst["y"] + (dst["height"] - 6 if below else 6)
    for k in range(1, 25):
        pg.mouse.move(src["x"] + 10, src["y"] + (ty - src["y"]) * k / 24)
        pg.wait_for_timeout(25)
    pg.mouse.up()


with sync_playwright() as p:
    b = p.chromium.launch(headless=True, executable_path=EXE)
    pg = b.new_page(viewport={"width": 1400, "height": 1300})
    errors = []
    pg.on("pageerror", lambda e: errors.append(str(e)))
    pg.goto("http://localhost:3000/login")
    pg.get_by_role("button", name="Continue with email").click()
    pg.fill("#login-email", "pham.an@demo.glitch.test")
    pg.fill("#login-password", os.environ["WS_PASSWORD"])
    pg.locator("form").get_by_role("button", name="Sign in", exact=False).last.click()
    pg.wait_for_url(lambda u: "/login" not in u, timeout=30000)
    pg.goto(URL)
    pg.wait_for_selector(H, timeout=30000)
    pg.add_style_tag(content="nextjs-portal{display:none!important}")
    pg.wait_for_timeout(800)
    print("arrows left:", pg.get_by_role("button", name="Move up").count())
    print("before:", flat(pg))
    print("sidebar before:", sidebar(pg))
    drag(pg, "#hoi-dap", "#cafe-chem-gio")
    pg.wait_for_timeout(800)
    print("right after drop:", flat(pg))
    pg.wait_for_timeout(3000)
    print("after 3s:", flat(pg))
    print("sidebar after 3s:", sidebar(pg))
    print("notice:", pg.locator("p.rounded-lg").first.inner_text())
    pg.screenshot(path=str(OUT / "drag-cross.png"))
    pg.reload()
    pg.wait_for_selector(H, timeout=30000)
    pg.add_style_tag(content="nextjs-portal{display:none!important}")
    pg.wait_for_timeout(1000)
    print("after reload:", flat(pg))
    # back: drag hoi-dap under #chia-se (last of Chung)
    drag(pg, "#hoi-dap", "#chia-se", below=True)
    pg.wait_for_timeout(3500)
    pg.reload()
    pg.wait_for_selector(H, timeout=30000)
    pg.wait_for_timeout(1000)
    print("restored:", flat(pg))
    print("page errors:", errors)
    b.close()
