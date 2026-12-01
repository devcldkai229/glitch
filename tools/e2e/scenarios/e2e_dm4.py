import os
from pathlib import Path

from playwright.sync_api import sync_playwright

EXE = str(Path.home() / "AppData/Local/ms-playwright/chromium-1248/chrome-win64/chrome.exe")
BASE = "http://localhost:3000"

with sync_playwright() as p:
    browser = p.chromium.launch(headless=True, executable_path=EXE)
    ctx = browser.new_context(viewport={"width": 1440, "height": 900})
    pg = ctx.new_page()
    pg.goto(f"{BASE}/login")
    pg.get_by_role("button", name="Continue with email").click()
    pg.fill("#login-email", "vu.thu.phuong@demo.glitch.test")
    pg.fill("#login-password", os.environ["WS_PASSWORD"])
    pg.locator("form").get_by_role("button", name="Sign in", exact=False).last.click()
    pg.wait_for_url(lambda u: "/login" not in u, timeout=30000)
    dms = pg.request.get(f"{BASE}/api/messaging/dms").json()
    dm_id = dms["items"][0]["id"]
    hist = pg.request.get(f"{BASE}/api/messaging/channels/{dm_id}/messages?limit=10").json()
    att = next(a for m in hist["items"] for a in m["attachments"])
    url = pg.request.get(f"{BASE}/api/messaging/attachments/{att['id']}/url")
    print("peer signed url:", url.status, att["scan_state"])
    signed = url.json()["url"]
    print("object fetch:", pg.request.get(signed).status)
    pg.goto(f"{BASE}/app/messages/{dm_id}")
    pg.add_style_tag(content="nextjs-portal{display:none!important}")
    pg.wait_for_timeout(4000)
    print("img rendered:", pg.locator("article img[src*='X-Amz'], article img[src*='localhost:4566'], article button img").count())
    pg.screenshot(path="tools/e2e/scenarios/out/dm/15-b-attachment.png")
    browser.close()
