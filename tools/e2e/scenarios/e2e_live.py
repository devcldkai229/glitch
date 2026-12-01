"""M5 E2E: host goes live with Chromium's fake camera → LiveKit stage → Egress → MediaMTX → LL-HLS
through Traefik; viewers play it with a grant, chat on the live lane, the host ends."""
import os
import re
import time
import urllib.error
import urllib.parse
import urllib.request
import uuid

from playwright.sync_api import expect, sync_playwright

exec(open(os.path.join(os.path.dirname(__file__), "e2e_glints.py"), encoding="utf-8").read().split("tmp = Path(")[0])

TAG = uuid.uuid4().hex[:6]
SHOTS = os.path.join(os.path.dirname(__file__), "glints-ui")


def hls_get(url):
    """GET through Traefik with Host hls.localhost (Python cannot resolve *.localhost)."""
    u = urllib.parse.urlsplit(url)
    req = urllib.request.Request(f"http://127.0.0.1{u.path}{'?' + u.query if u.query else ''}", headers={"Host": u.hostname})
    try:
        with urllib.request.urlopen(req, timeout=10) as r:
            return r.status, r.read().decode("utf-8", "replace")
    except urllib.error.HTTPError as e:
        return e.code, ""


def with_grant(url, grant):
    return url + ("&" if "?" in url else "?") + "grant=" + urllib.parse.quote(grant)


with sync_playwright() as p:
    b = p.chromium.launch(headless=True, executable_path=EXE, args=[
        "--use-fake-device-for-media-stream", "--use-fake-ui-for-media-stream", "--autoplay-policy=no-user-gesture-required"])
    A = login(b, "pham.an@demo.glitch.test")
    A.context.grant_permissions(["camera", "microphone"], origin=BASE)
    B = login(b, "vu.thu.phuong@demo.glitch.test")
    C = login(b, "ly.kim.hanh@demo.glitch.test")

    # End any broadcast A left running from an earlier attempt (one active per host).
    st, mine = gw(A, "GET", "broadcast", "/v1/me/broadcasts")
    for x in (mine or {}).get("items", []):
        if x["state"] in ("DRAFT", "STARTING", "LIVE", "RECONNECTING"):
            gw(A, "POST", "broadcast", f"/v1/broadcasts/{x['id']}/end")

    st, bc = gw(A, "POST", "broadcast", "/v1/broadcasts", {"origin_type": "PERSONAL", "title": f"E2E live {TAG}", "audience": "PUBLIC",
                                                            "discoverable": True, "orientation": "LANDSCAPE", "gifts_enabled": True})
    check("host creates a DRAFT", st == 201 and bc["state"] == "DRAFT", st)
    st, _ = gw(B, "GET", "broadcast", f"/v1/broadcasts/{bc['id']}")
    check("a draft is invisible to others", st == 404, st)
    st, _ = gw(A, "POST", "broadcast", f"/v1/broadcasts/{bc['id']}/start", headers={"If-Match": str(bc["version"])})
    check("start refused before the host is on stage", st == 409, st)
    st, _ = gw(B, "POST", "broadcast", f"/v1/broadcasts/{bc['id']}/stage", {"display_name": "x"})
    check("a viewer cannot take a stage seat", st == 404, st)

    # Studio: join the stage with the fake camera, then go live.
    A.goto(BASE + f"/app/live/studio?id={bc['id']}")
    A.get_by_role("button", name=re.compile("Join the stage|Lên sân khấu")).click()
    expect(A.get_by_role("button", name=re.compile("Go live now|Bắt đầu phát"))).to_be_enabled(timeout=30000)
    A.wait_for_function("() => { const v = document.querySelector('[data-testid=live-preview]'); return v && v.readyState >= 2; }", timeout=30000)
    check("host preview shows the fake camera", True)
    A.get_by_role("button", name=re.compile("Go live now|Bắt đầu phát")).click()
    state = A.locator("[data-testid=live-state]")
    t0 = time.time()
    try:
        expect(state).to_have_attribute("data-state", "LIVE", timeout=120000)
        check("STARTING → LIVE only after the origin serves a playable manifest", True, f"{time.time() - t0:.1f}s")
    except Exception as e:  # noqa: BLE001
        st, d = gw(A, "GET", "broadcast", f"/v1/broadcasts/{bc['id']}")
        check("STARTING → LIVE only after the origin serves a playable manifest", False, f"{d.get('state')} {d.get('failure_code')}")
    A.screenshot(path=os.path.join(SHOTS, "live-studio.png"))

    # Viewer: grant + HLS through the edge; the grant is required.
    st, pb = gw(B, "POST", "broadcast", f"/v1/broadcasts/{bc['id']}/playback")
    check("viewer gets a playback grant", st == 200 and pb["url"].startswith("http://hls.localhost/live/"), st)
    if st == 200:
        s_ok, body = hls_get(with_grant(pb["url"], pb["grant"]))
        s_no, _ = hls_get(pb["url"])
        s_bad, _ = hls_get(with_grant(pb["url"], pb["grant"][:-4] + "AAAA"))
        check("manifest with a grant → 200", s_ok == 200 and "#EXTM3U" in body, s_ok)
        check("manifest without a grant → 401", s_no == 401, s_no)
        check("manifest with a tampered grant → 401", s_bad == 401, s_bad)

    B.goto(BASE + f"/app/live/{bc['id']}")
    try:
        B.wait_for_function("() => { const v = document.querySelector('[data-testid=live-video]'); return v && v.readyState >= 2 && v.currentTime > 0.5; }", timeout=60000)
        check("viewer's player plays the stream", True)
        check("small audience gets the low-latency WebRTC path", B.locator("[data-testid=live-player]").get_attribute("data-mode") == "webrtc",
              B.locator("[data-testid=live-player]").get_attribute("data-mode"))
    except Exception:  # noqa: BLE001
        check("viewer's player plays the LL-HLS stream", False)
    B.screenshot(path=os.path.join(SHOTS, "live-watch.png"))

    # Live lane chat: B → C.
    C.goto(BASE + f"/app/live/{bc['id']}")
    expect(C.locator("[data-testid=live-chat-lines]")).to_be_visible(timeout=30000)
    # The lane keeps no history: C must be connected (chat box enabled) before B speaks.
    expect(C.get_by_role("textbox", name=re.compile("Say something|Nói gì đó"))).to_be_enabled(timeout=30000)
    box = B.get_by_role("textbox", name=re.compile("Say something|Nói gì đó"))
    expect(box).to_be_enabled(timeout=20000)
    box.fill(f"hello live {TAG}")
    box.press("Enter")
    try:
        expect(C.get_by_text(f"hello live {TAG}")).to_be_visible(timeout=15000)
        check("chat crosses the live lane to another viewer", True)
    except Exception:  # noqa: BLE001
        check("chat crosses the live lane to another viewer", False)
    try:
        expect(C.locator("[data-testid=live-viewers]")).to_contain_text(re.compile(r"[2-9]"), timeout=15000)
        check("viewer count reflects both viewers", True)
    except Exception:  # noqa: BLE001
        check("viewer count reflects both viewers", False, C.locator("[data-testid=live-viewers]").inner_text())

    # Moderation: ban C → C's chat refused.
    st, _ = gw(A, "POST", "broadcast", f"/v1/broadcasts/{bc['id']}/moderation", {"action": "BAN_CHAT", "user_id": gw(C, "GET", "identity", "/me")[1]["id"]})
    check("host bans C from chat", st == 204, st)
    C.wait_for_timeout(500)
    cbox = C.get_by_role("textbox", name=re.compile("Say something|Nói gì đó"))
    cbox.fill("am I banned")
    cbox.press("Enter")
    try:
        expect(C.get_by_text(re.compile("cannot chat|không thể chat"))).to_be_visible(timeout=10000)
        check("banned viewer's message is refused", True)
    except Exception:  # noqa: BLE001
        check("banned viewer's message is refused", False)

    st, lst = gw(B, "GET", "broadcast", "/v1/broadcasts/live")
    check("discoverable broadcast in Live now", st == 200 and bc["id"] in [x["id"] for x in lst["items"]], st)

    # End: viewers see the end, the origin stops serving.
    st, _ = gw(A, "POST", "broadcast", f"/v1/broadcasts/{bc['id']}/end")
    check("host ends", st == 200, st)
    try:
        expect(B.get_by_text(re.compile("This broadcast has ended|Buổi phát đã kết thúc"))).to_be_visible(timeout=20000)
        check("viewer sees the end", True)
    except Exception:  # noqa: BLE001
        check("viewer sees the end", False)
    if pb:
        time.sleep(2)
        s_after, _ = hls_get(with_grant(pb["url"], pb["grant"]))
        check("origin refuses reads after the end", s_after in (401, 404), s_after)
    b.close()

failed = [n for n, ok in results if not ok]
print(f"\n{len(results) - len(failed)}/{len(results)} passed")
if failed:
    print("failed:", failed)
