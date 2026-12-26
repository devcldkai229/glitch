import os, re, time
from pathlib import Path
from playwright.sync_api import sync_playwright
EXE = str(sorted((Path.home() / "AppData/Local/ms-playwright").glob("chromium-*/chrome-win64/chrome.exe"))[-1])
BASE = "http://localhost:3000"
CH = BASE + "/app/communities/hoi-deploy-khong-ngu-vinh/channels/01a1019f-aa40-7fe5-9bfe-fe23a75a6685"
OUT = "tools/e2e/scenarios/out/premium/"
def login(b, email):
    ctx = b.new_context(viewport={"width": 1440, "height": 900}, permissions=["microphone"])
    pg = ctx.new_page()
    pg.goto(BASE + "/login"); pg.get_by_role("button", name="Continue with email").click()
    pg.fill("#login-email", email); pg.fill("#login-password", os.environ["WS_PASSWORD"])
    pg.locator("form").get_by_role("button", name="Sign in", exact=False).last.click(); pg.wait_for_url(lambda u: "/login" not in u, timeout=30000)
    return pg
with sync_playwright() as p:
    b = p.chromium.launch(headless=True, executable_path=EXE, args=["--use-fake-ui-for-media-stream", "--use-fake-device-for-media-stream", "--autoplay-policy=no-user-gesture-required"])
    a = login(b, "vu.thu.phuong@demo.glitch.test"); v = login(b, "pham.an@demo.glitch.test")
    for pg in (v, a):
        pg.goto(CH); pg.wait_for_load_state("networkidle"); pg.add_style_tag(content="nextjs-portal{display:none!important}")
    v.wait_for_timeout(2000)
    calls = []
    a.on("request", lambda r: "effects/voice-join" in r.url and calls.append(r.url))
    a.get_by_text("Wave 28048").first.scroll_into_view_if_needed()
    t0 = time.time()
    a.get_by_text("Wave 28048").first.click()
    try:
        v.wait_for_selector("text=/joined voice|vừa vào kênh thoại/", timeout=20000)
        print("PASS viewer sees the voice intro after a UI join", round(time.time() - t0, 1), "s")
        v.wait_for_timeout(1200); v.screenshot(path=OUT + "voice-join-ui.png")
    except Exception as e:
        print("FAIL viewer sees the voice intro after a UI join", str(e)[:120])
    print("client asked for the voice-join effect:", len(calls))
    a.wait_for_timeout(1500)
    tile = a.locator("[data-voice-user]").count()
    print("joiner's own stage tiles:", tile)
    a.screenshot(path=OUT + "voice-join-self.png")
    a.request.fetch(BASE + "/api/gw/media/v1/voice/leave", method="POST", data={}, headers={"Origin": BASE, "Content-Type": "application/json"})
    b.close()
