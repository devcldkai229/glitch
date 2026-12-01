import os
import re
import time
from pathlib import Path

from playwright.sync_api import sync_playwright

EXE = str(Path.home() / "AppData/Local/ms-playwright/chromium-1248/chrome-win64/chrome.exe")
BASE = "http://localhost:3000"
OUT = Path("tools/e2e/scenarios/out/dm")
HIDE = "nextjs-portal{display:none!important}"
PNG = Path(__file__).with_name("e2e_cat.png")


def login(browser, email, errors):
    ctx = browser.new_context(viewport={"width": 1440, "height": 900})
    pg = ctx.new_page()
    pg.on("pageerror", lambda e: errors.append(f"{email}: {e}"))
    pg.on("response", lambda r: r.status >= 400 and "deletion-request" not in r.url and "/api/stickers/file" not in r.url
          and errors.append(f"{email.split('@')[0]} {r.status} {r.request.method} {r.url[:110]}"))
    pg.goto(f"{BASE}/login")
    pg.get_by_role("button", name="Continue with email").click()
    pg.fill("#login-email", email)
    pg.fill("#login-password", os.environ["WS_PASSWORD"])
    pg.locator("form").get_by_role("button", name="Sign in", exact=False).last.click()
    pg.wait_for_url(lambda u: "/login" not in u, timeout=30000)
    return pg


def api(pg, method, path, data=None):
    r = pg.request.fetch(f"{BASE}{path}", method=method, data=data, headers={"Origin": BASE})
    try:
        return r.status, r.json()
    except Exception:
        return r.status, None


def timed(label, fn, timeout=10.0):
    t0 = time.time()
    while time.time() - t0 < timeout:
        try:
            if fn():
                print(f"  {label}: {int((time.time() - t0) * 1000)} ms")
                return True
        except Exception:
            pass
        time.sleep(0.1)
    print(f"  {label}: TIMEOUT")
    return False


# A tiny valid PNG (1x1) for the upload.
PNG.write_bytes(bytes.fromhex(
    "89504e470d0a1a0a0000000d49484452000000010000000108060000001f15c4890000000d4944415478da63f8cfc0f01f0005000201"
    "e5274de30000000049454e44ae426082"))

with sync_playwright() as p:
    browser = p.chromium.launch(headless=True, executable_path=EXE)
    errors: list[str] = []
    a = login(browser, "pham.an@demo.glitch.test", errors)
    b = login(browser, "vu.thu.phuong@demo.glitch.test", errors)
    _, me_b = api(b, "GET", "/api/gw/identity/me")
    b_id, b_handle = me_b["id"], me_b["handle"]

    # 1. Private profile: friend sees all, stranger sees the locked card.
    st, card = api(a, "GET", f"/api/profile/{b_handle}")
    print("friend view:", st, "restricted=", card.get("restricted"), "bio?", card.get("bio") is not None)
    api(a, "DELETE", f"/api/gw/identity/me/friends/{b_id}")
    st, card = api(a, "GET", f"/api/profile/{b_handle}")
    print("stranger view:", st, "restricted=", card.get("restricted"), "bio=", card.get("bio"), "mutual=", len(card.get("mutual", [])))
    a.goto(f"{BASE}/app/u/{b_handle}")
    a.add_style_tag(content=HIDE)
    timed("locked card shown", lambda: a.get_by_text(re.compile("This account is private|Tài khoản này đang ở chế độ riêng tư")).count() > 0, 15)
    a.screenshot(path=str(OUT / "10-private-locked.png"))
    # be friends again (A asks, B accepts)
    api(a, "POST", "/api/gw/identity/me/friends", {"user_id": b_id})
    _, me_a = api(a, "GET", "/api/gw/identity/me")
    print("re-friend:", api(b, "POST", f"/api/gw/identity/me/friends/{me_a['id']}/accept")[0])
    a.reload()
    a.add_style_tag(content=HIDE)
    timed("friend sees full card", lambda: a.get_by_text(re.compile("This account is private|Tài khoản này đang ở chế độ riêng tư")).count() == 0
          and a.get_by_role("tab").count() > 0, 15)
    a.screenshot(path=str(OUT / "11-private-friend.png"))

    # 2. Open the DM on both sides.
    st, dm = api(a, "POST", "/api/messaging/dms", {"user_id": b_id})
    dm_id = dm["id"]
    a.goto(f"{BASE}/app/messages/{dm_id}")
    b.goto(f"{BASE}/app/messages/{dm_id}")
    for pg in (a, b):
        pg.add_style_tag(content=HIDE)
        pg.wait_for_selector("textarea", timeout=20000)

    # 3. Typing: A types, B sees the indicator.
    a.locator("textarea").first.type("Đang gõ thử", delay=40)
    timed("B sees typing", lambda: b.get_by_text(re.compile("is typing|đang nhập")).count() > 0, 8)
    b.screenshot(path=str(OUT / "12-b-typing.png"))
    a.locator("textarea").first.fill("")

    # 4. Attachment: A uploads a PNG and sends it.
    a.locator('input[type="file"]').first.set_input_files(str(PNG))
    timed("upload finished", lambda: a.locator("footer li").count() > 0 and a.locator("footer li [role=status]").count() == 0, 15)
    a.locator("textarea").first.fill("Ảnh đính kèm")
    a.locator("textarea").first.press("Enter")
    timed("B gets the attachment message", lambda: b.get_by_text("Ảnh đính kèm").count() > 0, 10)
    st, hist = api(b, "GET", f"/api/messaging/channels/{dm_id}/messages?limit=5")
    att = [m["attachments"] for m in hist["items"] if m.get("body") == "Ảnh đính kèm"]
    print("attachments on message:", [(x["filename"], x["scan_state"]) for x in (att[0] if att else [])])

    # 5. Pin: B pins A's message; A sees it in the pins list live.
    row = b.locator("article", has_text="Ảnh đính kèm").first
    row.hover()
    row.get_by_role("button", name=re.compile("Pin message|Ghim tin nhắn")).click()
    timed("A sees pin badge", lambda: a.get_by_role("button", name=re.compile("Pinned messages|Tin nhắn đã ghim")).locator("span").count() > 0, 10)
    print("pins api:", len(api(a, "GET", f"/api/messaging/channels/{dm_id}/pins")[1]["items"]))

    # 6. Thread: A replies in a thread on that message; B sees the reply count and the reply.
    row_a = a.locator("article", has_text="Ảnh đính kèm").first
    row_a.hover()
    row_a.get_by_role("button", name=re.compile("Reply in thread|Trả lời trong thread")).first.click()
    a.wait_for_selector("aside textarea", timeout=10000)
    a.locator("aside textarea").fill("Trả lời trong thread nè")
    a.locator("aside textarea").press("Enter")
    timed("A thread reply shown", lambda: a.locator("aside").get_by_text("Trả lời trong thread nè").count() > 0, 10)
    timed("B sees '1 reply'", lambda: b.get_by_role("button", name=re.compile("^(1 reply|1 phản hồi)$")).count() > 0, 10)
    b.get_by_role("button", name=re.compile("^(1 reply|1 phản hồi)$")).first.click()
    timed("B reads the thread reply", lambda: b.locator("aside").get_by_text("Trả lời trong thread nè").count() > 0, 10)
    a.screenshot(path=str(OUT / "13-a-thread.png"))
    b.screenshot(path=str(OUT / "14-b-thread.png"))

    print("errors:", errors[:12])
    browser.close()
