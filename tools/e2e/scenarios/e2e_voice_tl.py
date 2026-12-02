import os, time
from pathlib import Path
from playwright.sync_api import sync_playwright
EXE = str(Path.home() / "AppData/Local/ms-playwright/chromium-1248/chrome-win64/chrome.exe")
BASE = "http://localhost:3000"; CID = "01a08233-e564-7ae8-b2a1-f1e36dad4e76"; SLUG = "hoi-deploy-khong-ngu-vinh"
with sync_playwright() as p:
    br = p.chromium.launch(headless=True, executable_path=EXE, args=["--use-fake-device-for-media-stream","--use-fake-ui-for-media-stream"])
    ctx = br.new_context(viewport={"width": 1440, "height": 900}, permissions=["microphone"])
    pg = ctx.new_page()
    pg.goto(f"{BASE}/login"); pg.get_by_role("button", name="Continue with email").click()
    pg.fill("#login-email", "pham.an@demo.glitch.test"); pg.fill("#login-password", os.environ["WS_PASSWORD"])
    pg.locator("form").get_by_role("button", name="Sign in", exact=False).last.click(); pg.wait_for_url(lambda u: "/login" not in u, timeout=30000)
    ch = pg.request.post(f"{BASE}/api/gw/community/v1/communities/{CID}/channels", data={"name": f"tl {int(time.time())%100000}", "channel_type": "VOICE"}).json()["id"]
    pg.goto(f"{BASE}/app/communities/{SLUG}/channels/{ch}")
    btn = pg.get_by_role("button", name="Join voice").or_(pg.get_by_role("button", name="Tham gia thoại")).first
    btn.wait_for(); pg.wait_for_timeout(3000)
    T0 = [0.0]
    ev = []
    pg.on("request", lambda r: T0[0] and ("voice" in r.url or "rtc" in r.url or "livekit" in r.url) and ev.append((time.time()-T0[0], "req", r.method, r.url[:90])))
    pg.on("requestfinished", lambda r: T0[0] and ("voice" in r.url or "rtc" in r.url or "livekit" in r.url) and ev.append((time.time()-T0[0], "done", r.method, r.url[:90])))
    pg.on("websocket", lambda w: T0[0] and ev.append((time.time()-T0[0], "ws", "", w.url[:90])))
    T0[0] = time.time()
    btn.click()
    pg.get_by_text("Voice connected").or_(pg.get_by_text("Đã kết nối thoại")).first.wait_for(timeout=20000)
    ev.append((time.time()-T0[0], "CONNECTED", "", ""))
    for e in ev: print(f"{e[0]*1000:7.0f}ms {e[1]:9} {e[2]:4} {e[3]}")
    pg.request.post(f"{BASE}/api/gw/media/v1/voice/leave", data={})
    br.close()
