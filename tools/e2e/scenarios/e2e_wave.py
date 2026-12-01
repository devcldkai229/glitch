import os
import time
from pathlib import Path

from playwright.sync_api import sync_playwright

EXE = str(Path.home() / "AppData/Local/ms-playwright/chromium-1248/chrome-win64/chrome.exe")
BASE = "http://localhost:3000"
CID = "01a08233-e564-7ae8-b2a1-f1e36dad4e76"
SLUG = "hoi-deploy-khong-ngu-vinh"
OUT = Path("tools/e2e/scenarios/out/voice")
A_NAME, B_NAME = "Phạm An", "Vũ Thu Phương"


def login(br, email):
    ctx = br.new_context(viewport={"width": 1440, "height": 900}, permissions=["microphone", "camera"])
    pg = ctx.new_page()
    pg.goto(f"{BASE}/login")
    pg.get_by_role("button", name="Continue with email").click()
    pg.fill("#login-email", email)
    pg.fill("#login-password", os.environ["WS_PASSWORD"])
    pg.locator("form").get_by_role("button", name="Sign in", exact=False).last.click()
    pg.wait_for_url(lambda u: "/login" not in u, timeout=30000)
    return pg


WAVE_JS = """(name) => {
  const out = { sidebar: false, tile: false, scale: 0 };
  for (const li of document.querySelectorAll("nav ul li")) {
    if (li.offsetParent && li.textContent.includes(name)) {
      const w = li.querySelector('[data-active]'); if (w) out.sidebar = true;
    }
  }
  for (const li of document.querySelectorAll("li.aspect-video")) {
    if (li.textContent.includes(name)) {
      const w = li.querySelector('[data-active]');
      if (w) {
        out.tile = true;
        for (const b of w.children) { const m = /scaleY\\(([0-9.]+)\\)/.exec(b.style.transform); if (m) out.scale = Math.max(out.scale, +m[1]); }
      }
    }
  }
  return out;
}"""

with sync_playwright() as p:
    base = ["--use-fake-device-for-media-stream", "--use-fake-ui-for-media-stream", "--autoplay-policy=no-user-gesture-required"]
    wav = str(Path(__file__).with_name("voice_like.wav")).replace("\\", "/")
    br_a = p.chromium.launch(headless=True, executable_path=EXE, args=base + [f"--use-file-for-fake-audio-capture={wav}"])
    br = p.chromium.launch(headless=True, executable_path=EXE, args=base)
    a = login(br_a, "pham.an@demo.glitch.test")
    b = login(br, "vu.thu.phuong@demo.glitch.test")
    ch = a.request.post(f"{BASE}/api/gw/community/v1/communities/{CID}/channels",
                        data={"name": f"Wave {int(time.time()) % 100000}", "channel_type": "VOICE"}).json()["id"]
    url = f"{BASE}/app/communities/{SLUG}/channels/{ch}"
    for pg in (a, b):
        pg.goto(url)
        pg.add_style_tag(content="nextjs-portal{display:none!important}")
        pg.get_by_role("button", name="Tham gia thoại").or_(pg.get_by_role("button", name="Join voice")).first.click()
    for pg in (a, b):
        pg.get_by_text("Đã kết nối thoại").or_(pg.get_by_text("Voice connected")).first.wait_for(timeout=20000)
    # B mutes itself so only A talks.
    b.get_by_role("button", name="Tắt mic").or_(b.get_by_role("button", name="Mute")).first.click()
    seen = {"sidebar": False, "tile": False, "scale": 0}
    shot = False
    end = time.time() + 8
    while time.time() < end:
        r = b.evaluate(WAVE_JS, A_NAME)
        seen["sidebar"] |= r["sidebar"]
        seen["tile"] |= r["tile"]
        seen["scale"] = max(seen["scale"], r["scale"])
        if r["sidebar"] and r["tile"] and not shot:
            b.screenshot(path=str(OUT / "13-b-wave-speaking.png"))
            shot = True
        time.sleep(0.05)
    print("A wave on B side:", seen)
    samples = []
    for _ in range(40):
        samples.append(b.evaluate("""() => { const li=[...document.querySelectorAll('li.aspect-video')][0]; const w=li&&li.querySelector('[data-active]'); if(!w) return null; return [...w.children].map(c=>+(/scaleY\(([0-9.]+)\)/.exec(c.style.transform)||[0,0])[1]); }"""))
        time.sleep(0.07)
    print("bar samples:", [s_ and [round(x,2) for x in s_] for s_ in samples[::4]])
    big = [s_ for s_ in samples if s_ and max(s_) > 0.6]
    if big:
        for _ in range(30):
            v = b.evaluate("""() => { const li=[...document.querySelectorAll('li.aspect-video')][0]; const w=li&&li.querySelector('[data-active]'); return w ? Math.max(...[...w.children].map(c=>+(/scaleY\(([0-9.]+)\)/.exec(c.style.transform)||[0,0])[1])) : 0; }""")
            if v > 0.7:
                li = b.locator('li.aspect-video').first
                li.screenshot(path=str(OUT / "15-tile-wave-peak.png"))
                break
            time.sleep(0.02)
    mine = b.evaluate(WAVE_JS, B_NAME)
    print("muted B shows no wave for itself:", not mine["sidebar"] and not mine["tile"])
    ring = b.evaluate("() => [...document.querySelectorAll('li.aspect-video')].some(li => li.className.includes('border-glitch-success'))")
    print("speaking ring on A's tile (continuous voice):", ring)
    b.screenshot(path=str(OUT / "13-b-wave-speaking.png"))
    b.locator("nav").first.screenshot(path=str(OUT / "14-b-wave-sidebar.png"))
    br.close()
    br_a.close()
