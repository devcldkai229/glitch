"""Voice Phase 1 E2E (GL-ADR-032): two demo accounts, Chromium fake media.

A = pham.an (owner of the community, MANAGE_CHANNELS + moderation)
B = vu.thu.phuong (member)
"""
import os
import sys
import time
from pathlib import Path

from playwright.sync_api import sync_playwright

EXE = str(Path.home() / "AppData/Local/ms-playwright/chromium-1248/chrome-win64/chrome.exe")
BASE = "http://localhost:3000"
CID = "01a08233-e564-7ae8-b2a1-f1e36dad4e76"
SLUG = "hoi-deploy-khong-ngu-vinh"
OUT = Path("tools/e2e/scenarios/out/voice")
OUT.mkdir(parents=True, exist_ok=True)
A_NAME, B_NAME = "Phạm An", "Vũ Thu Phương"

results: list[tuple[str, bool, str]] = []


def check(name, ok, detail=""):
    results.append((name, bool(ok), detail))
    print(("PASS " if ok else "FAIL ") + name + (f" — {detail}" if detail else ""), flush=True)


# Collect every RTCPeerConnection so the test can read getStats.
PC_HOOK = """
(() => {
  const Orig = window.RTCPeerConnection;
  window.__pcs = [];
  window.RTCPeerConnection = function (...a) { const pc = new Orig(...a); window.__pcs.push(pc); return pc; };
  window.RTCPeerConnection.prototype = Orig.prototype;
  Object.setPrototypeOf(window.RTCPeerConnection, Orig);
})();
"""

STATS_JS = """
async () => {
  let inBytes = 0, outBytes = 0, pcs = 0;
  for (const pc of window.__pcs || []) {
    if (pc.connectionState === 'closed') continue;
    pcs++;
    const s = await pc.getStats();
    s.forEach(r => {
      if (r.type === 'inbound-rtp' && r.kind === 'audio') inBytes += r.bytesReceived || 0;
      if (r.type === 'outbound-rtp' && r.kind === 'audio') outBytes += r.bytesSent || 0;
    });
  }
  return { inBytes, outBytes, pcs, total: (window.__pcs || []).length };
}
"""


def login(browser, email, errors):
    ctx = browser.new_context(viewport={"width": 1440, "height": 900}, permissions=["microphone"])
    ctx.add_init_script(PC_HOOK)
    pg = ctx.new_page()
    pg.on("pageerror", lambda e: errors.append(f"{email}: {e}"))
    pg.on("response", lambda r: r.status >= 500 and errors.append(f"{email} {r.status} {r.request.method} {r.url[:140]}"))
    pg.goto(f"{BASE}/login")
    pg.get_by_role("button", name="Continue with email").click()
    pg.fill("#login-email", email)
    pg.fill("#login-password", os.environ["WS_PASSWORD"])
    pg.locator("form").get_by_role("button", name="Sign in", exact=False).last.click()
    pg.wait_for_url(lambda u: "/login" not in u, timeout=30000)
    return pg


def L(pg, en, vi):
    return vi if pg.evaluate("document.documentElement.lang") == "vi" else en


def hide_overlay(pg):
    pg.add_style_tag(content="nextjs-portal{display:none!important}")


def wait_connected(pg, timeout=20000):
    pg.get_by_text(L(pg, "Voice connected", "Đã kết nối thoại")).first.wait_for(timeout=timeout)


def delta_in(pg, secs=2.5):
    a = pg.evaluate(STATS_JS)
    pg.wait_for_timeout(int(secs * 1000))
    b = pg.evaluate(STATS_JS)
    return b["inBytes"] - a["inBytes"], b


def sidebar_has(pg, name):
    # Only the visible voice rosters (hidden cached pages keep other lists).
    rows = pg.locator("nav ul[aria-label$='in voice'] li, nav ul[aria-label$='kênh thoại'] li").filter(has_text=name)
    return any(rows.nth(i).is_visible() for i in range(rows.count()))


errors: list[str] = []
with sync_playwright() as p:
    browser = p.chromium.launch(
        headless=True,
        executable_path=EXE,
        args=[
            "--use-fake-device-for-media-stream",
            "--use-fake-ui-for-media-stream",
            "--autoplay-policy=no-user-gesture-required",
        ],
    )
    a = login(browser, "pham.an@demo.glitch.test", errors)
    b = login(browser, "vu.thu.phuong@demo.glitch.test", errors)

    # 1. A (community admin) creates a voice channel with a 1-seat limit.
    r = a.request.post(
        f"{BASE}/api/gw/community/v1/communities/{CID}/channels",
        data={"name": f"Voice E2E {int(time.time()) % 100000}", "channel_type": "VOICE", "user_limit": 1},
    )
    check("create VOICE channel (limit 1)", r.status in (200, 201), f"HTTP {r.status}")
    if r.status not in (200, 201):
        print(r.text()[:400])
        sys.exit(1)
    ch = r.json()
    CH = ch["id"]
    VER = ch.get("version", 1)
    check("user_limit stored", ch.get("user_limit") == 1, str(ch.get("user_limit")))
    url = f"{BASE}/app/communities/{SLUG}/channels/{CH}"

    for pg in (a, b):
        pg.goto(url)
        hide_overlay(pg)
    a.get_by_role("button", name=L(a, "Join voice", "Tham gia thoại")).wait_for(timeout=20000)
    b.get_by_role("button", name=L(b, "Join voice", "Tham gia thoại")).wait_for(timeout=20000)
    check("voice icon in sidebar", a.locator("nav a[href$='/channels/" + CH + "'] svg.lucide-volume-2").count() == 1)

    # 2. A joins; B sees A under the channel (roster delta over Realtime).
    t0 = time.time()
    a.get_by_role("button", name=L(a, "Join voice", "Tham gia thoại")).click()
    wait_connected(a)
    t_conn = time.time() - t0
    check("A connected (click → RTC)", True, f"{t_conn * 1000:.0f} ms")
    deadline = time.time() + 10
    while time.time() < deadline and not sidebar_has(b, A_NAME):
        b.wait_for_timeout(50)
    check("B sees A in the sidebar roster", sidebar_has(b, A_NAME), f"{(time.time() - t0) * 1000:.0f} ms after click")
    a.screenshot(path=str(OUT / "01-a-joined.png"))

    # 3. Room full for B (limit 1).
    b.get_by_role("button", name=L(b, "Room is full", "Phòng đã đầy")).wait_for(timeout=5000)
    full = b.request.post(f"{BASE}/api/bff/voice/join/{CH}", data={"idempotency_key": "01a30000-0000-7000-8000-00000000f001"})
    check("third seat refused (ROOM_FULL 409)", full.status == 409 and "ROOM_FULL" in full.text(), f"HTTP {full.status}")

    # 4. A raises the limit to 2; B joins.
    pr = a.request.patch(
        f"{BASE}/api/gw/community/v1/channels/{CH}", data={"user_limit": 2}, headers={"If-Match": f'"{VER}"'}
    )
    if pr.status == 428 or pr.status == 412:
        cur = a.request.get(f"{BASE}/api/gw/community/v1/channels/{CH}").json()
        pr = a.request.patch(
            f"{BASE}/api/gw/community/v1/channels/{CH}",
            data={"user_limit": 2},
            headers={"If-Match": f'"{cur.get("version")}"'},
        )
    check("patch user_limit → 2", pr.status == 200, f"HTTP {pr.status} {pr.text()[:120] if pr.status != 200 else ''}")
    t_lim = time.time()
    join_btn = b.get_by_role("button", name=L(b, "Join voice", "Tham gia thoại"))
    while time.time() - t_lim < 10:
        if join_btn.count() and join_btn.is_enabled():
            break
        b.wait_for_timeout(500)
        if time.time() - t_lim > 3:
            b.reload()
            hide_overlay(b)
            b.wait_for_timeout(1500)
    check("B's UI picks up the new limit", join_btn.count() > 0, f"{(time.time() - t_lim) * 1000:.0f} ms")
    join_btn.click()
    wait_connected(b)
    check("B connected", True)
    a.wait_for_timeout(1500)
    check("A sees B in the roster", sidebar_has(a, B_NAME))

    # 5. Audio flows both ways (fake mic tone, VAD mode).
    db, sb = delta_in(b)
    da, sa = delta_in(a)
    check("B receives audio from A", db > 2000, f"+{db} bytes / 2.5s")
    check("A receives audio from B", da > 2000, f"+{da} bytes / 2.5s")
    b.screenshot(path=str(OUT / "02-b-stage-two.png"))

    # 6. Mute: A mutes → B sees the icon and audio stops.
    a.get_by_role("button", name=L(a, "Mute", "Tắt mic")).first.click()
    b.wait_for_timeout(1500)
    muted_icon = b.locator("nav ul[aria-label$='in voice'] li, nav ul[aria-label$='kênh thoại'] li").filter(has_text=A_NAME).locator("svg.lucide-mic-off").count()
    check("B sees A's mute icon", muted_icon >= 1)
    db_m, _ = delta_in(b)
    check("no audio from A while muted", db_m < 1500, f"+{db_m} bytes / 2.5s")
    a.get_by_role("button", name=L(a, "Unmute", "Bật mic")).first.click()
    a.wait_for_timeout(1000)

    # 7. Push-to-talk on A.
    a.evaluate(
        "() => localStorage.setItem('glitch.voice.prefs.v1', JSON.stringify({inputMode:'ptt', pttKey:'KeyV', pttReleaseMs:150}))"
    )
    a.get_by_role("button", name=L(a, "Voice settings", "Cài đặt thoại")).first.click()
    a.get_by_text(L(a, "Push to talk", "Nhấn để nói"), exact=True).click()
    a.keyboard.press("Escape")
    a.wait_for_timeout(800)
    db_idle, _ = delta_in(b)
    check("PTT idle: B gets no audio from A", db_idle < 1500, f"+{db_idle} bytes / 2.5s")
    a.locator("main, body").first.click(position={"x": 700, "y": 300})  # focus the page, not an input
    a.keyboard.down("v")
    a.wait_for_timeout(500)
    db_talk, _ = delta_in(b, 2.0)
    a.keyboard.up("v")
    check("PTT held: B receives audio", db_talk > 1500, f"+{db_talk} bytes / 2s")
    a.screenshot(path=str(OUT / "03-a-ptt.png"))
    a.get_by_role("button", name=L(a, "Voice settings", "Cài đặt thoại")).first.click()
    a.get_by_text(L(a, "Voice activity", "Nhận diện giọng nói"), exact=True).click()
    a.keyboard.press("Escape")

    # 8. Navigation keeps the call: same PeerConnections, audio still flowing.
    before = a.evaluate(STATS_JS)
    a.goto(f"{BASE}/app/messages") if False else a.get_by_role("link", name=L(a, "Messages", "Tin nhắn")).first.click()
    a.wait_for_url("**/app/messages**", timeout=15000)
    a.wait_for_timeout(1500)
    after = a.evaluate(STATS_JS)
    dock = a.get_by_text(L(a, "Voice connected", "Đã kết nối thoại")).count()
    check("call survives navigation (dock + same PC)", dock >= 1 and after["total"] == before["total"], f"pcs {before['total']}→{after['total']}")
    db_nav, _ = delta_in(b)
    check("B still receives A after A navigates", db_nav > 2000, f"+{db_nav} bytes")
    a.screenshot(path=str(OUT / "04-a-other-page-dock.png"))

    # 9. Moderator disconnect: A removes B.
    # Back through the dock link (client navigation): a reload would end the call.
    a.locator("section a[href$='/channels/" + CH + "']").first.click()
    a.wait_for_url("**/channels/" + CH, timeout=15000)
    a.wait_for_timeout(1500)
    check("A still in the call after coming back", a.get_by_text(L(a, "Voice connected", "Đã kết nối thoại")).count() >= 1)
    tile = a.locator("li.aspect-video", has_text=B_NAME).first
    tile.hover()
    tile.get_by_role("button", name=L(a, f"Voice actions for {B_NAME}", f"Thao tác thoại với {B_NAME}")).click()
    a.get_by_role("menuitem", name=L(a, "Disconnect from voice", "Ngắt khỏi kênh thoại")).click()
    t1 = time.time()
    ok = False
    while time.time() - t1 < 10:
        if b.get_by_text(L(b, "Voice connected", "Đã kết nối thoại")).count() == 0:
            ok = True
            break
        b.wait_for_timeout(100)
    check("moderator disconnect ends B's call", ok, f"{(time.time() - t1) * 1000:.0f} ms")
    t2 = time.time()
    while time.time() - t2 < 6 and sidebar_has(a, B_NAME):
        a.wait_for_timeout(100)
    check("B removed from A's roster", not sidebar_has(a, B_NAME), f"{(time.time() - t2) * 1000:.0f} ms")
    if sidebar_has(a, B_NAME):
        a.screenshot(path=str(OUT / "98-roster-stale.png"))
        print("stage tiles:", a.locator("li.aspect-video").all_inner_texts())
    b.screenshot(path=str(OUT / "05-b-disconnected.png"))

    # 10. Leave.
    btns = a.get_by_role("button", name=L(a, "Disconnect", "Ngắt kết nối"), exact=True)
    print("disconnect buttons:", btns.count(), [btns.nth(i).is_visible() for i in range(btns.count())])
    try:
        btns.last.click(timeout=8000)
    except Exception as e:
        a.screenshot(path=str(OUT / "99-fail.png"))
        print("ERR click", str(e).splitlines()[-6:])
    a.wait_for_timeout(1500)
    check("A left; roster empty", not sidebar_has(b, A_NAME))
    browser.close()

print()
print(f"{sum(1 for _, ok, _ in results if ok)}/{len(results)} passed")
for e in errors[:15]:
    print("ERR", e)
