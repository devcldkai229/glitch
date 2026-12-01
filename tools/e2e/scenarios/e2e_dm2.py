import os
import re
from pathlib import Path

from playwright.sync_api import sync_playwright

EXE = str(Path.home() / "AppData/Local/ms-playwright/chromium-1248/chrome-win64/chrome.exe")
BASE = "http://localhost:3000"
OUT = Path("tools/e2e/scenarios/out/dm")
HIDE = "nextjs-portal{display:none!important}"


def login(browser, email, errors, viewport):
    ctx = browser.new_context(viewport=viewport)
    pg = ctx.new_page()
    pg.on("pageerror", lambda e: errors.append(f"{email}: {e}"))
    pg.on("response", lambda r: r.status >= 400 and "deletion-request" not in r.url and "/api/stickers/file" not in r.url
          and errors.append(f"{r.status} {r.request.method} {r.url[:120]}"))
    pg.goto(f"{BASE}/login")
    pg.get_by_role("button", name="Continue with email").click()
    pg.fill("#login-email", email)
    pg.fill("#login-password", os.environ["WS_PASSWORD"])
    pg.locator("form").get_by_role("button", name="Sign in", exact=False).last.click()
    pg.wait_for_url(lambda u: "/login" not in u, timeout=30000)
    return pg


with sync_playwright() as p:
    browser = p.chromium.launch(headless=True, executable_path=EXE)
    errors: list[str] = []
    a = login(browser, "pham.an@demo.glitch.test", errors, {"width": 1440, "height": 900})
    dms = a.request.get(f"{BASE}/api/messaging/dms").json()
    dm = dms["items"][0]
    peer = dms["profiles"][dm["peer_user_id"]] if "profiles" in dms else None
    print("inbox items:", len(dms["items"]), "peer:", peer and peer["handle"])
    a.goto(f"{BASE}/app/messages/{dm['id']}")
    a.add_style_tag(content=HIDE)
    a.wait_for_selector("article", timeout=20000)
    row = a.locator("article").last
    row.hover()
    a.wait_for_timeout(200)
    row.get_by_role("button", name=re.compile("❤️$")).click()
    a.wait_for_timeout(1500)
    chips = row.locator("button[aria-pressed]")
    print("chip texts after react:", [c.inner_text().replace("\n", " ") for c in chips.all()])
    row.hover()
    row.get_by_role("button", name=re.compile("❤️$")).first.click()
    a.wait_for_timeout(1500)
    print("chip texts after un-react:", [c.inner_text().replace("\n", " ") for c in row.locator("button[aria-pressed]").all()])

    # Profile card from the DM header.
    a.locator("header").get_by_role("button").nth(0).click() if False else a.get_by_role("button", name=re.compile("View profile|Xem hồ sơ")).last.click()
    a.wait_for_timeout(2000)
    dialog = a.get_by_role("dialog")
    print("profile dialog buttons:", [t for t in dialog.get_by_role("button").all_inner_texts() if t.strip()][:6])
    a.screenshot(path=str(OUT / "7-a-profile-card.png"))
    a.keyboard.press("Escape")

    # Phone width: inbox list on /app/messages, conversation full screen with back.
    m = login(browser, "vu.thu.phuong@demo.glitch.test", errors, {"width": 390, "height": 844})
    m.goto(f"{BASE}/app/messages")
    m.add_style_tag(content=HIDE)
    m.wait_for_timeout(2500)
    m.screenshot(path=str(OUT / "8-mobile-inbox.png"))
    m.locator('a[href^="/app/messages/0"]').first.click()
    m.wait_for_url(re.compile(r"/app/messages/[0-9a-f-]{36}$"))
    m.add_style_tag(content=HIDE)
    m.wait_for_timeout(2500)
    m.screenshot(path=str(OUT / "9-mobile-conversation.png"))
    print("mobile back link:", m.get_by_role("link", name=re.compile("Back to messages|Quay lại tin nhắn")).count())
    print("errors:", errors[:10])
    browser.close()
