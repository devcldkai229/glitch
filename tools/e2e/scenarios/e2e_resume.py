import os
import re
import time
from pathlib import Path

from playwright.sync_api import sync_playwright

EXE = str(Path.home() / "AppData/Local/ms-playwright/chromium-1248/chrome-win64/chrome.exe")
BASE = "http://localhost:3000"
CID = "01a08233-e564-7ae8-b2a1-f1e36dad4e76"
SLUG = "hoi-deploy-khong-ngu-vinh"
OUT = Path("tools/e2e/scenarios/out/voice")
A_NAME, B_NAME = "Phạm An", "Vũ Thu Phương"
results = []


def check(name, ok, detail=""):
    results.append(bool(ok))
    print(("PASS " if ok else "FAIL ") + name + (f" — {detail}" if detail else ""), flush=True)


def poll(fn, secs=10, step=0.1):
    end = time.time() + secs
    while time.time() < end:
        try:
            if fn():
                return True
        except Exception:
            pass
        time.sleep(step)
    return False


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


def connected(pg):
    loc = pg.get_by_text("Đã kết nối thoại").or_(pg.get_by_text("Voice connected"))
    return any(loc.nth(i).is_visible() for i in range(loc.count()))


ROSTER = "nav ul[aria-label$='in voice'] li, nav ul[aria-label$='kênh thoại'] li"


def in_roster(pg, name):
    rows = pg.locator(ROSTER).filter(has_text=name)
    return any(rows.nth(i).is_visible() for i in range(rows.count()))


with sync_playwright() as p:
    base = ["--use-fake-device-for-media-stream", "--use-fake-ui-for-media-stream"]
    wav = str(Path(__file__).with_name("voice_like.wav")).replace("\\", "/")
    br_a = p.chromium.launch(headless=True, executable_path=EXE, args=base + [f"--use-file-for-fake-audio-capture={wav}"])
    br_b = p.chromium.launch(headless=True, executable_path=EXE, args=base)
    a = login(br_a, "pham.an@demo.glitch.test")
    b = login(br_b, "vu.thu.phuong@demo.glitch.test")
    ch = a.request.post(f"{BASE}/api/gw/community/v1/communities/{CID}/channels",
                        data={"name": f"Resume {int(time.time()) % 100000}", "channel_type": "VOICE"}).json()["id"]
    url = f"{BASE}/app/communities/{SLUG}/channels/{ch}"
    for pg in (a, b):
        pg.goto(url)
        pg.add_style_tag(content="nextjs-portal{display:none!important}")
        pg.get_by_role("button", name="Tham gia thoại").or_(pg.get_by_role("button", name="Join voice")).first.click()
    for pg in (a, b):
        poll(lambda: connected(pg), 20)
    b.get_by_role("button", name="Tắt mic").or_(b.get_by_role("button", name="Mute")).first.click()

    # Call timer in the sidebar row and on the stage.
    row = b.locator("nav a[href$='/channels/" + ch + "']").first
    t1 = row.inner_text()
    b.wait_for_timeout(2100)
    t2 = row.inner_text()
    m1, m2 = re.search(r"(\d+):(\d\d)", t1), re.search(r"(\d+):(\d\d)", t2)
    check("call timer shown in the sidebar", m1 is not None and m2 is not None, f"{t1!r} → {t2!r}")
    if m1 and m2:
        s1 = int(m1[1]) * 60 + int(m1[2])
        s2 = int(m2[1]) * 60 + int(m2[2])
        check("call timer ticks", s2 > s1, f"{s1}s → {s2}s")

    # Ripple and channel icon while A talks.
    rip = poll(lambda: b.evaluate("""(n) => [...document.querySelectorAll('li')].some(li => li.offsetParent && li.textContent.includes(n) && li.querySelector('.voice-ripple'))""", A_NAME), 8, 0.05)
    check("ripple rings around A's avatar (B side)", rip)
    icon = poll(lambda: b.locator(f"nav a[href$='/channels/{ch}'] svg.voice-icon-pulse").count() > 0, 8, 0.05)
    check("voice channel icon turns green while someone talks", icon)
    for _ in range(60):
        if b.evaluate("""(n) => [...document.querySelectorAll('li.aspect-video')].some(li => li.textContent.includes(n) && li.querySelector('.voice-ripple'))""", A_NAME):
            b.screenshot(path=str(OUT / "16-ripple-timer.png"))
            break
        b.wait_for_timeout(50)

    # F5 during a call: A comes back automatically.
    t0 = time.time()
    a.reload()
    back = poll(lambda: connected(a), 20)
    check("after F5 A is back in the call automatically", back, f"{(time.time() - t0) * 1000:.0f} ms")
    check("B sees A in the room again", poll(lambda: in_roster(b, A_NAME), 10))
    check("A's sidebar shows itself in the room", poll(lambda: in_roster(a, A_NAME), 10))

    # Explicit leave, then F5: no auto-join.
    a.get_by_role("button", name="Ngắt kết nối", exact=True).or_(a.get_by_role("button", name="Disconnect", exact=True)).last.click()
    poll(lambda: not connected(a), 8)
    a.reload()
    a.wait_for_timeout(5000)
    check("after leaving, F5 does not rejoin", not connected(a))

    # Resizable sidebar, remembered across reloads.
    aside = b.locator("aside").filter(has=b.locator("[role=separator]")).last
    w0 = aside.bounding_box()["width"]
    sep = aside.locator("[role=separator]").first
    box = sep.bounding_box()
    b.mouse.move(box["x"] + box["width"] / 2, box["y"] + 200)
    b.mouse.down()
    b.mouse.move(box["x"] + 120, box["y"] + 200, steps=8)
    b.mouse.up()
    w1 = aside.bounding_box()["width"]
    check("sidebar widens by dragging", w1 > w0 + 80, f"{w0:.0f}px → {w1:.0f}px")
    b.reload()
    b.wait_for_timeout(3000)
    aside = b.locator("aside").filter(has=b.locator("[role=separator]")).last
    w2 = aside.bounding_box()["width"]
    check("sidebar width remembered after reload", abs(w2 - w1) < 4, f"{w2:.0f}px")
    b.screenshot(path=str(OUT / "17-wide-sidebar.png"))
    br_a.close()
    br_b.close()

print(f"{sum(results)}/{len(results)} passed")
