import os
import time
import uuid
from pathlib import Path

from playwright.sync_api import sync_playwright

EXE = str(Path.home() / "AppData/Local/ms-playwright/chromium-1248/chrome-win64/chrome.exe")
BASE = "http://localhost:3000"
CID = "01a08233-e564-7ae8-b2a1-f1e36dad4e76"
SLUG = "hoi-deploy-khong-ngu-vinh"
OUT = Path("tools/e2e/scenarios/out/voice")
res = []


def check(n, ok, d=""):
    res.append(bool(ok))
    print(("PASS " if ok else "FAIL ") + n + (f" — {d}" if d else ""), flush=True)


def poll(fn, secs=10):
    end = time.time() + secs
    while time.time() < end:
        try:
            if fn():
                return True
        except Exception:
            pass
        time.sleep(0.15)
    return False


def login(br, email):
    pg = br.new_context(viewport={"width": 1440, "height": 900}, permissions=["microphone"]).new_page()
    pg.goto(f"{BASE}/login")
    pg.get_by_role("button", name="Continue with email").click()
    pg.fill("#login-email", email)
    pg.fill("#login-password", os.environ["WS_PASSWORD"])
    pg.locator("form").get_by_role("button", name="Sign in", exact=False).last.click()
    pg.wait_for_url(lambda u: "/login" not in u, timeout=30000)
    return pg


with sync_playwright() as p:
    br = p.chromium.launch(headless=True, executable_path=EXE, args=["--use-fake-device-for-media-stream", "--use-fake-ui-for-media-stream"])
    a = login(br, "pham.an@demo.glitch.test")
    b = login(br, "vu.thu.phuong@demo.glitch.test")
    ch = a.request.post(f"{BASE}/api/gw/community/v1/communities/{CID}/channels",
                        data={"name": f"Chat {int(time.time()) % 100000}", "channel_type": "VOICE"}).json()["id"]
    url = f"{BASE}/app/communities/{SLUG}/channels/{ch}"
    a.goto(url)
    a.add_style_tag(content="nextjs-portal{display:none!important}")
    a.get_by_role("button", name="Tham gia thoại").or_(a.get_by_role("button", name="Join voice")).first.click()
    poll(lambda: a.get_by_text("Đã kết nối thoại").or_(a.get_by_text("Voice connected")).count() > 0, 20)
    a.wait_for_timeout(2000)

    def send(text):
        r = b.request.post(f"{BASE}/api/messaging/channels/{ch}/messages", data={"client_message_id": str(uuid.uuid4()), "body": text})
        return r.status

    st = send("Chào mọi người, nghe rõ không?")
    check("B sends a message to the voice channel chat", st in (200, 201), f"HTTP {st}")
    toast = poll(lambda: a.locator("[data-sonner-toast]").filter(has_text="nghe rõ không").count() > 0, 10)
    check("A gets a toast with the message (chat closed)", toast)
    a.screenshot(path=str(OUT / "18-chat-toast.png"))
    send("Tin thứ hai")
    badge = poll(lambda: a.get_by_role("button", name="Trò chuyện, 2 tin chưa đọc").or_(a.get_by_role("button", name="Chat, 2 unread")).count() > 0, 10)
    check("Chat button shows 2 unread", badge)
    a.get_by_role("button", name="Trò chuyện", exact=False).or_(a.get_by_role("button", name="Chat", exact=False)).first.click()
    cleared = poll(lambda: a.get_by_role("button", name="Trò chuyện, 2 tin chưa đọc").or_(a.get_by_role("button", name="Chat, 2 unread")).count() == 0, 6)
    check("opening the chat clears the badge", cleared)
    check("messages visible in the chat panel", poll(lambda: a.get_by_text("Tin thứ hai").count() > 0, 6))
    before = a.locator("[data-sonner-toast]").count()
    send("Tin khi chat đang mở")
    a.wait_for_timeout(2500)
    check("no toast while the chat is open", a.locator("[data-sonner-toast]").filter(has_text="Tin khi chat").count() == 0)

    # Off-page: A goes to Messages while in the call.
    a.get_by_role("link", name="Tin nhắn").or_(a.get_by_role("link", name="Messages")).first.click()
    a.wait_for_url("**/app/messages**", timeout=15000)
    send("Tin khi đang ở trang khác")
    off = poll(lambda: a.locator("[data-sonner-toast]").filter(has_text="Chat").count() + a.locator("[data-sonner-toast]").filter(has_text="Mở chat").count() > 0, 10)
    check("toast on another page while in the call", off)
    a.screenshot(path=str(OUT / "19-chat-toast-offpage.png"))
    br.close()
print(f"{sum(res)}/{len(res)} passed")
