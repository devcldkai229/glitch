import os
import re
import time
from pathlib import Path

from playwright.sync_api import sync_playwright

EXE = str(Path.home() / "AppData/Local/ms-playwright/chromium-1248/chrome-win64/chrome.exe")
BASE = "http://localhost:3000"
OUT = Path("tools/e2e/scenarios/out/dm")
OUT.mkdir(parents=True, exist_ok=True)
A_EMAIL, B_EMAIL = "pham.an@demo.glitch.test", "vu.thu.phuong@demo.glitch.test"
HIDE = "nextjs-portal{display:none!important}"


def login(browser, email, errors):
    ctx = browser.new_context(viewport={"width": 1440, "height": 900})
    pg = ctx.new_page()
    pg.on("pageerror", lambda e: errors.append(f"{email}: {e}"))
    pg.on("response", lambda r: r.status >= 400 and errors.append(f"{email} {r.status} {r.request.method} {r.url[:140]}"))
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
        body = r.json()
    except Exception:
        body = None
    return r.status, body


def go(pg, path):
    pg.goto(f"{BASE}{path}")
    pg.add_style_tag(content=HIDE)


def timed(label, fn, timeout=10.0):
    t0 = time.time()
    while time.time() - t0 < timeout:
        if fn():
            print(f"  {label}: {int((time.time() - t0) * 1000)} ms")
            return True
        time.sleep(0.1)
    print(f"  {label}: TIMEOUT after {timeout}s")
    return False


with sync_playwright() as p:
    browser = p.chromium.launch(headless=True, executable_path=EXE)
    errors: list[str] = []
    a = login(browser, A_EMAIL, errors)
    b = login(browser, B_EMAIL, errors)
    _, me_a = api(a, "GET", "/api/gw/identity/me")
    _, me_b = api(b, "GET", "/api/gw/identity/me")
    a_id, b_id, b_handle = me_a["id"], me_b["id"], me_b["handle"]
    print("A", me_a["handle"], "B", b_handle)

    # Clean slate: no friendship between them.
    print("reset:", api(a, "DELETE", f"/api/gw/identity/me/friends/{b_id}")[0])

    # 1. A sends a request by username from the Add friend tab.
    go(a, "/app/messages/friends")
    a.get_by_role("tab", name="Add friend").click()
    a.get_by_placeholder("Username, e.g. hoa_nguyen").fill(b_handle)
    a.get_by_role("button", name="Send request").click()
    timed("A sees 'request sent'", lambda: a.get_by_text("Friend request sent").count() > 0)
    a.screenshot(path=str(OUT / "1-a-add-friend.png"))

    # 2. B: Pending shows it live (realtime friends invalidation), with a badge.
    go(b, "/app/messages/friends")
    b.get_by_role("tab", name=re.compile("Pending|Đang chờ")).click()
    timed("B sees incoming request", lambda: b.get_by_role("button", name=re.compile("^(Accept|Chấp nhận)$")).count() > 0, 15)
    b.screenshot(path=str(OUT / "2-b-pending.png"))
    st, notif = api(b, "GET", "/api/bff/notifications?limit=5")
    kinds = [i.get("type") for i in (notif or {}).get("items", [])][:5]
    print("B notifications (newest):", kinds)

    # 3. B accepts; A's relation turns FRIENDS without reload.
    b.get_by_role("button", name=re.compile("^(Accept|Chấp nhận)$")).first.click()
    timed("B accept reflected", lambda: b.get_by_role("button", name=re.compile("^(Accept|Chấp nhận)$")).count() == 0)
    a.get_by_role("tab", name=re.compile("^(All|Tất cả)$")).click()
    timed("A sees B in All friends (realtime)", lambda: a.get_by_text(me_b["display_name"]).count() > 0, 15)
    a.screenshot(path=str(OUT / "3-a-friends.png"))

    # 4. A opens the DM from the friend row and sends a text.
    a.get_by_role("button", name=re.compile("^(Message|Nhắn tin)$")).first.click()
    a.wait_for_url(re.compile(r"/app/messages/[0-9a-f-]{36}$"), timeout=15000)
    a.add_style_tag(content=HIDE)
    dm_id = a.url.rsplit("/", 1)[-1]
    print("dm:", dm_id)
    box = a.get_by_placeholder(re.compile(f"(Message|Nhắn cho) @{re.escape(me_b['display_name'])}"))
    box.wait_for(timeout=15000)
    text = f"Xin chào {me_b['display_name']} 👋 ({int(time.time())})"
    t0 = time.time()
    box.fill(text)
    box.press("Enter")
    timed("A optimistic row", lambda: a.get_by_text(text).count() > 0, 5)
    timed("A server ack (no 'Sending')", lambda: a.get_by_text(re.compile("^(Sending…|Đang gửi…)$")).count() == 0, 10)

    # 5. B: inbox shows it with an unread badge, live.
    go(b, "/app/messages")
    timed("B inbox row + unread", lambda: b.locator(f'a[href="/app/messages/{dm_id}"]').count() > 0
          and b.locator(f'a[href="/app/messages/{dm_id}"] [aria-label*="unread"], a[href="/app/messages/{dm_id}"] [aria-label*="chưa đọc"]').count() > 0, 15)
    rail = b.locator('a[href="/app/messages"][aria-label*="("]').count()
    print("B rail badge present:", rail > 0)
    b.screenshot(path=str(OUT / "4-b-inbox.png"))
    b.locator(f'a[href="/app/messages/{dm_id}"]').first.click()
    b.wait_for_url(f"**/app/messages/{dm_id}")
    b.add_style_tag(content=HIDE)
    timed("B sees A's message", lambda: b.get_by_text(text).count() > 0, 10)

    # 6. B replies; A receives it without reload (user stream → history invalidation).
    reply = f"Chào bạn! Mình nhận được rồi ({int(time.time())})"
    bbox = b.get_by_placeholder(re.compile(f"(Message|Nhắn cho) @{re.escape(me_a['display_name'])}"))
    bbox.fill(reply)
    bbox.press("Enter")
    timed("A receives reply live", lambda: a.get_by_text(reply).count() > 0, 10)

    # 7. A sends a sticker; B reacts to the text.
    a.locator("footer button[aria-expanded]").nth(1).click()
    a.wait_for_timeout(1500)
    tiles = a.locator('[role="dialog"] button img, [role="grid"] button img, div button img')
    print("sticker tiles:", tiles.count())
    if tiles.count() > 0:
        tiles.first.click()
        timed("B receives sticker", lambda: b.locator('article img[alt]').count() > 0, 10)
    row = b.locator("article", has_text=text).first
    row.hover()
    row.get_by_role("button", name=re.compile("(Add reaction|Thả cảm xúc) ❤️")).click()
    timed("A sees reaction live", lambda: a.locator("article", has_text=text).locator("button[aria-pressed]").count() > 0, 10)

    a.wait_for_timeout(800)
    a.screenshot(path=str(OUT / "5-a-conversation.png"))
    b.screenshot(path=str(OUT / "6-b-conversation.png"))
    st, dms = api(b, "GET", "/api/messaging/dms")
    print("B inbox unread after reading:", [d["unread"] for d in dms["items"] if d["id"] == dm_id])

    # 8. Profile card from A: shows Friends + Message.
    print("negative: stranger history ->", api(a, "GET", f"/api/messaging/channels/{dm_id}/messages")[0], "(A, expect 200)")
    print("page errors:", errors[:10])
    browser.close()
