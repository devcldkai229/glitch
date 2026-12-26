import os
import time
from pathlib import Path

from playwright.sync_api import sync_playwright

EXE = str(Path.home() / "AppData/Local/ms-playwright/chromium-1248/chrome-win64/chrome.exe")
CH = "http://localhost:3000/app/communities/hoi-deploy-khong-ngu-vinh/channels/01a1019f-aa40-7fe5-9bfe-fe23a75a6685"
OUT = Path("tools/e2e/scenarios/out/stickers")
OUT.mkdir(parents=True, exist_ok=True)
PW = os.environ["WS_PASSWORD"]


def login(b, email, errors, files):
    ctx = b.new_context(viewport={"width": 1500, "height": 900})
    pg = ctx.new_page()
    pg.on("console", lambda m: m.type == "error" and errors.append(f"{email}: {m.text[:200]}"))
    pg.on("pageerror", lambda e: errors.append(f"{email}: pageerror {e}"))
    pg.on("response", lambda r: "/api/stickers/file/" in r.url and files.append((r.status, r.headers.get("cache-control", ""), r.url)))
    pg.goto("http://localhost:3000/login")
    pg.get_by_role("button", name="Continue with email").click()
    pg.fill("#login-email", email)
    pg.fill("#login-password", PW)
    pg.locator("form").get_by_role("button", name="Sign in", exact=False).last.click()
    pg.wait_for_url(lambda u: "/login" not in u, timeout=30000)
    pg.goto(CH)
    pg.wait_for_load_state("networkidle")
    pg.wait_for_timeout(1500)
    pg.add_style_tag(content="nextjs-portal{display:none!important;pointer-events:none!important}")
    return pg


def sticker_imgs(pg):
    return pg.evaluate("""() => [...document.querySelectorAll('article[id^=msg-] img[src*="/api/stickers/file/"]')]
        .map(i => ({id: i.src.split('/file/')[1], ok: i.complete && i.naturalWidth > 0, w: i.getBoundingClientRect().width}))""")


with sync_playwright() as p:
    b = p.chromium.launch(headless=True, executable_path=EXE)
    errors, files_a, files_b = [], [], []
    a = login(b, "pham.an@demo.glitch.test", errors, files_a)
    bb = login(b, "vu.thu.phuong@demo.glitch.test", errors, files_b)
    seeded = sticker_imgs(a)
    print("seeded stickers visible:", seeded)
    a.screenshot(path=str(OUT / "1-seeded.png"))

    files_a.clear()
    a.get_by_role("button", name="Stickers", exact=True).first.click()
    a.wait_for_selector("[role=dialog] [data-sticker]", timeout=15000)
    a.wait_for_timeout(1500)
    print("picker open: file requests", len(files_a), "cells", a.locator("[role=dialog] [data-sticker]").count())
    a.screenshot(path=str(OUT / "2-picker.png"))

    a.get_by_label("Search stickers (English or Vietnamese)").fill("mèo")
    a.wait_for_timeout(1200)
    cells = a.locator("[role=dialog] [data-sticker]")
    print("search 'mèo' results:", cells.count())
    a.screenshot(path=str(OUT / "3-search.png"))
    # Prefer an animated one: hover then favorite, then send.
    target = cells.nth(0)
    target.hover()
    a.wait_for_timeout(500)
    label = target.get_attribute("aria-label")
    fav = a.get_by_role("button", name="Add to favorites")
    if fav.count():
        fav.first.click()
        a.wait_for_timeout(600)
    before_a = len(sticker_imgs(a))
    before_b = len(sticker_imgs(bb))
    t0 = time.time()
    target.click()
    a.wait_for_function(f"() => document.querySelectorAll('article[id^=msg-] img[src*=\"/api/stickers/file/\"]').length > {before_a}", timeout=15000)
    print("sender sees sticker after", round(time.time() - t0, 2), "s:", label)
    bb.wait_for_function(f"() => document.querySelectorAll('article[id^=msg-] img[src*=\"/api/stickers/file/\"]').length > {before_b}", timeout=20000)
    print("second user sees it (realtime) after", round(time.time() - t0, 2), "s")
    a.wait_for_timeout(1500)
    print("sender imgs:", sticker_imgs(a)[-1])
    print("second imgs:", sticker_imgs(bb)[-1])
    a.screenshot(path=str(OUT / "4-sent.png"))
    bb.screenshot(path=str(OUT / "5-second-user.png"))

    files_a.clear()
    a.reload()
    a.wait_for_load_state("networkidle")
    a.wait_for_timeout(1500)
    a.add_style_tag(content="nextjs-portal{display:none!important;pointer-events:none!important}")
    print("after reload:", sticker_imgs(a)[-1])
    a.get_by_role("button", name="Stickers", exact=True).first.click()
    a.wait_for_selector("[role=dialog]", timeout=10000)
    a.get_by_role("button", name="Recently used").first.click()
    a.wait_for_timeout(1000)
    print("recents cells:", a.locator("[role=dialog] [data-sticker]").count(),
          "first:", a.locator("[role=dialog] [data-sticker]").first.get_attribute("aria-label"))
    a.get_by_role("button", name="Favorites").first.click()
    a.wait_for_timeout(1000)
    print("favorites cells:", a.locator("[role=dialog] [data-sticker]").count())
    a.screenshot(path=str(OUT / "6-favorites.png"))
    codes = {}
    for s, cc, _ in files_a:
        codes[s] = codes.get(s, 0) + 1
    print("file responses after reload:", codes, "cache-control sample:", files_a[0][1] if files_a else None)
    print("console errors:", len(errors))
    for e in errors[:10]:
        print("  ", e)
    b.close()
