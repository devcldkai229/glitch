"""Voice + video E2E (GL-ADR-032 Phase 1 + 2): two demo accounts, Chromium fake media.

A = pham.an (community owner: MANAGE_CHANNELS + moderation)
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
HEADLESS = os.environ.get("HEADED") != "1"

results: list[tuple[str, bool, str]] = []


def check(name, ok, detail=""):
    results.append((name, bool(ok), detail))
    print(("PASS " if ok else "FAIL ") + name + (f" — {detail}" if detail else ""), flush=True)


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
  const out = { audioIn: 0, videoIn: 0, videoInTracks: 0, total: (window.__pcs || []).length };
  for (const pc of window.__pcs || []) {
    if (pc.connectionState === 'closed') continue;
    const s = await pc.getStats();
    s.forEach(r => {
      if (r.type === 'inbound-rtp' && r.kind === 'audio') out.audioIn += r.bytesReceived || 0;
      if (r.type === 'inbound-rtp' && r.kind === 'video') { out.videoIn += r.bytesReceived || 0; out.videoInTracks++; }
    });
  }
  return out;
}
"""

# Real decoded signal: RMS of every remote <audio> element through WebAudio (fake mic = beeps).
RMS_JS = """
async () => {
  const els = [...document.querySelectorAll('#glitch-voice-audio audio')];
  if (!els.length) return { els: 0, rms: 0 };
  const ctx = new AudioContext();
  await ctx.resume();
  let max = 0;
  const analysers = els.filter(e => e.srcObject).map(e => {
    const src = ctx.createMediaStreamSource(e.srcObject);
    const an = ctx.createAnalyser(); an.fftSize = 2048; src.connect(an); return an;
  });
  const buf = new Float32Array(2048);
  for (let i = 0; i < 30; i++) {
    await new Promise(r => setTimeout(r, 50));
    for (const an of analysers) {
      an.getFloatTimeDomainData(buf);
      let s = 0; for (const v of buf) s += v * v;
      max = Math.max(max, Math.sqrt(s / buf.length));
    }
  }
  ctx.close();
  return { els: els.length, rms: max };
}
"""


def login(browser, email, errors):
    ctx = browser.new_context(viewport={"width": 1440, "height": 900}, permissions=["microphone", "camera"])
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


def delta(pg, key, secs=2.5):
    a = pg.evaluate(STATS_JS)
    pg.wait_for_timeout(int(secs * 1000))
    b = pg.evaluate(STATS_JS)
    return b[key] - a[key], b


ROSTER = "nav ul[aria-label$='in voice'] li, nav ul[aria-label$='kênh thoại'] li"


def roster_row(pg, name):
    rows = pg.locator(ROSTER).filter(has_text=name)
    for i in range(rows.count()):
        if rows.nth(i).is_visible():
            return rows.nth(i)
    return None


def poll(fn, secs=8, step=100):
    end = time.time() + secs
    while time.time() < end:
        if fn():
            return True
        time.sleep(step / 1000)
    return fn()


errors: list[str] = []
with sync_playwright() as p:
    browser = p.chromium.launch(
        headless=HEADLESS,
        executable_path=EXE,
        args=[
            "--use-fake-device-for-media-stream",
            "--use-fake-ui-for-media-stream",
            "--auto-select-desktop-capture-source=Entire screen",
            "--autoplay-policy=no-user-gesture-required",
        ],
    )
    a = login(browser, "pham.an@demo.glitch.test", errors)
    b = login(browser, "vu.thu.phuong@demo.glitch.test", errors)

    # 1. Channel with a 1-seat limit.
    r = a.request.post(f"{BASE}/api/gw/community/v1/communities/{CID}/channels",
                       data={"name": f"Video E2E {int(time.time()) % 100000}", "channel_type": "VOICE", "user_limit": 1})
    check("create VOICE channel (limit 1)", r.status in (200, 201), f"HTTP {r.status}")
    if r.status not in (200, 201):
        print(r.text()[:300])
        sys.exit(1)
    ch = r.json()
    CH, VER = ch["id"], ch.get("version", 1)
    url = f"{BASE}/app/communities/{SLUG}/channels/{CH}"
    for pg in (a, b):
        pg.goto(url)
        hide_overlay(pg)
    join_a = a.get_by_role("button", name=L(a, "Join voice", "Tham gia thoại"))
    join_b = b.get_by_role("button", name=L(b, "Join voice", "Tham gia thoại"))
    join_a.wait_for(timeout=20000)
    join_b.wait_for(timeout=20000)
    header_badge = a.locator("header, div").get_by_text(L(a, "Voice", "Đàm thoại"), exact=True).count()
    check("header badge translated", header_badge >= 1)

    # 2. A joins; B sees A in the sidebar.
    t0 = time.time()
    join_a.click()
    wait_connected(a)
    check("A connected (click → RTC)", True, f"{(time.time() - t0) * 1000:.0f} ms")
    check("B sees A in the roster", poll(lambda: roster_row(b, A_NAME) is not None), f"{(time.time() - t0) * 1000:.0f} ms after click")

    # 3. Full room: warning in the UI, the server refuses (409).
    check("B sees the full-room warning", poll(lambda: b.get_by_text(L(b, "Room is full", "Phòng đã đầy")).count() > 0, 5))
    full = b.request.post(f"{BASE}/api/bff/voice/join/{CH}", data={"idempotency_key": "01a30000-0000-7000-8000-00000000f002"})
    check("second seat refused (ROOM_FULL 409)", full.status == 409 and "ROOM_FULL" in full.text(), f"HTTP {full.status}")

    # 4. Raise the limit; B's UI follows without a reload (realtime channel.updated).
    cur = a.request.get(f"{BASE}/api/gw/community/v1/channels/{CH}").json()
    pr = a.request.patch(f"{BASE}/api/gw/community/v1/channels/{CH}", data={"user_limit": 2},
                         headers={"If-Match": f'"{cur.get("version", VER)}"'})
    check("patch user_limit → 2", pr.status == 200, f"HTTP {pr.status}")
    t1 = time.time()
    gone = poll(lambda: b.get_by_text(L(b, "Room is full", "Phòng đã đầy")).count() == 0, 10)
    check("B's UI picks up the new limit (no reload)", gone, f"{(time.time() - t1) * 1000:.0f} ms")
    join_b.click()
    wait_connected(b)
    check("B connected", True)
    check("A sees B in the roster", poll(lambda: roster_row(a, B_NAME) is not None))

    # 5. Audio: bytes and a real decoded signal both ways.
    db, _ = delta(b, "audioIn")
    da, _ = delta(a, "audioIn")
    check("B receives audio bytes from A", db > 2000, f"+{db} B/2.5s")
    check("A receives audio bytes from B", da > 2000, f"+{da} B/2.5s")
    rb = b.evaluate(RMS_JS)
    check("B hears a real signal (RMS)", rb["rms"] > 0.005, f"{rb}")

    # 6. Server deafen then undeafen B: audio stops, then comes back.
    def mod_action(target_name, label_en, label_vi):
        a.goto(url) if False else None
        tile = a.locator("li.aspect-video", has_text=target_name).first
        tile.hover()
        tile.get_by_role("button", name=L(a, f"Voice actions for {target_name}", f"Thao tác thoại với {target_name}")).click()
        a.get_by_role("menuitem", name=L(a, label_en, label_vi)).click()

    mod_action(B_NAME, "Server deafen", "Tắt nghe (máy chủ)")
    b.wait_for_timeout(1500)
    dd, _ = delta(b, "audioIn")
    check("server-deafened B receives no audio", dd < 1500, f"+{dd} B/2.5s")
    mod_action(B_NAME, "Remove server deafen", "Bỏ tắt nghe (máy chủ)")
    b.wait_for_timeout(2500)
    du, _ = delta(b, "audioIn")
    check("undeafened B hears again (resubscribed)", du > 2000, f"+{du} B/2.5s")

    # 7. Camera: A turns it on; B sees the video and the sidebar icon.
    a.get_by_role("button", name=L(a, "Turn on camera", "Bật camera")).first.click()
    on = poll(lambda: a.get_by_role("button", name=L(a, "Turn off camera", "Tắt camera")).count() > 0, 15)
    check("A camera on", on)
    vid = poll(lambda: b.evaluate("() => [...document.querySelectorAll('li.aspect-video video')].some(v => v.videoWidth > 0)"), 15)
    check("B renders A's camera (videoWidth > 0)", vid)
    dv, sv = delta(b, "videoIn")
    check("B receives camera video bytes", dv > 20000, f"+{dv} B/2.5s, tracks={sv['videoInTracks']}")
    row = roster_row(b, A_NAME)
    check("sidebar camera icon for A", row is not None and row.locator("svg.lucide-video").count() > 0)
    b.screenshot(path=str(OUT / "10-b-camera.png"))

    # 8. Screen share: A shares; B sees LIVE, downloads nothing until Watch.
    a.get_by_role("button", name=L(a, "Share screen", "Chia sẻ màn hình")).first.click()
    shared = poll(lambda: a.get_by_role("button", name=L(a, "Stop sharing", "Dừng chia sẻ")).count() > 0, 15)
    check("A screen share on", shared)
    if not shared:
        a.screenshot(path=str(OUT / "98-share-failed.png"))
        print("toasts:", a.locator("[data-sonner-toast]").all_inner_texts())
    live = poll(lambda: (roster_row(b, A_NAME) is not None) and roster_row(b, A_NAME).get_by_text("LIVE").count() > 0, 8)
    check("sidebar LIVE badge for A", live)
    _, s0 = delta(b, "videoIn", 1.0)
    check("before Watch: only the camera is received", s0["videoInTracks"] == 1, f"video tracks={s0['videoInTracks']}")
    watch = b.get_by_role("button", name=L(b, "Watch stream", "Xem stream"))
    if watch.count():
        watch.first.click()
        b.wait_for_timeout(2500)
        dw, sw = delta(b, "videoIn")
        check("after Watch: the screen is received", sw["videoInTracks"] >= 2 and dw > 20000, f"+{dw} B/2.5s, tracks={sw['videoInTracks']}")
        b.screenshot(path=str(OUT / "11-b-watching-screen.png"))

        # 9. Mini-player: B navigates away, the stream keeps playing in the floating window.
        b.get_by_role("link", name=L(b, "Messages", "Tin nhắn")).first.click()
        b.wait_for_url("**/app/messages**", timeout=15000)
        mini = poll(lambda: b.evaluate(
            "() => { const r = document.querySelector('[role=region][aria-label]'); const v = r && r.querySelector('video'); return Boolean(v && v.videoWidth > 0); }"), 10)
        check("mini-player shows the stream on another page", mini)
        b.screenshot(path=str(OUT / "12-b-miniplayer.png"))
        b.get_by_role("button", name=L(b, "Back to the voice channel", "Quay lại kênh thoại")).first.click()
        b.wait_for_url("**/channels/" + CH, timeout=15000)
        check("mini-player back button returns to the channel", True)

    # 10. Moderator stops B's camera? A moderates itself is not allowed: B turns on camera, A stops it.
    b.get_by_role("button", name=L(b, "Turn on camera", "Bật camera")).first.click()
    b_on = poll(lambda: b.get_by_role("button", name=L(b, "Turn off camera", "Tắt camera")).count() > 0, 15)
    check("B camera on", b_on)
    a.wait_for_timeout(1500)
    mod_action(B_NAME, "Turn off their camera", "Tắt camera của họ")
    stopped = poll(lambda: b.get_by_role("button", name=L(b, "Turn on camera", "Bật camera")).count() > 0, 10)
    check("moderator stop-camera turns B's camera off", stopped)
    check("B's camera tile no longer has video on A's side",
          poll(lambda: not a.evaluate(f"() => [...document.querySelectorAll('li.aspect-video')].some(li => li.textContent.includes({B_NAME!r}) && li.querySelector('video'))"), 8))

    # 11. A stops sharing: LIVE disappears for B.
    if shared:
        a.get_by_role("button", name=L(a, "Stop sharing", "Dừng chia sẻ")).first.click()
        gone_live = poll(lambda: roster_row(b, A_NAME) is not None and roster_row(b, A_NAME).get_by_text("LIVE").count() == 0, 10)
        check("stop sharing clears LIVE", gone_live)

    # 12. Navigation keeps the call; moderator disconnect; leave.
    before = a.evaluate(STATS_JS)
    a.get_by_role("link", name=L(a, "Messages", "Tin nhắn")).first.click()
    a.wait_for_url("**/app/messages**", timeout=15000)
    a.wait_for_timeout(1500)
    after = a.evaluate(STATS_JS)
    check("call survives navigation (same PCs)", after["total"] == before["total"], f"pcs {before['total']}→{after['total']}")
    a.locator("section a[href$='/channels/" + CH + "']").first.click()
    a.wait_for_url("**/channels/" + CH, timeout=15000)
    a.wait_for_timeout(1000)
    mod_action(B_NAME, "Disconnect from voice", "Ngắt khỏi kênh thoại")
    def b_connected_visible():
        loc = b.get_by_text(L(b, "Voice connected", "Đã kết nối thoại"))
        return any(loc.nth(i).is_visible() for i in range(loc.count()))
    ended = poll(lambda: not b_connected_visible(), 10)
    check("moderator disconnect ends B's call", ended)
    if not ended:
        print("B room state:", b.evaluate("() => { const r = window.__glitchVoiceRoom; return r ? { state: r.state, id: r.localParticipant.identity } : null }"))
        print("B toasts:", b.locator("[data-sonner-toast]").all_inner_texts())
        b.screenshot(path=str(OUT / "97-b-after-disconnect.png"))
    check("B removed from A's roster", poll(lambda: roster_row(a, B_NAME) is None, 6))
    a.get_by_role("button", name=L(a, "Disconnect", "Ngắt kết nối"), exact=True).last.click()
    check("A left; roster empty", poll(lambda: roster_row(b, A_NAME) is None, 6))
    browser.close()

print()
print(f"{sum(1 for _, ok, _ in results if ok)}/{len(results)} passed")
for e in errors[:15]:
    print("ERR", e)
