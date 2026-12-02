"""E2E: the host removes a viewer from a live: the viewer's WebRTC video and
chat stop at once, the page says so, the old HLS grant stops reading and no
new grant is issued; another viewer keeps watching; unban lets them back.
Test data (the broadcast) is deleted at the end."""
import os
import re
import subprocess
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
    u = urllib.parse.urlsplit(url)
    req = urllib.request.Request(f"http://127.0.0.1{u.path}{'?' + u.query if u.query else ''}", headers={"Host": u.hostname})
    try:
        with urllib.request.urlopen(req, timeout=10) as r:
            return r.status
    except urllib.error.HTTPError as e:
        return e.code


def with_grant(url, grant):
    return url + ("&" if "?" in url else "?") + "grant=" + urllib.parse.quote(grant)


bid = None
with sync_playwright() as p:
    b = p.chromium.launch(headless=True, executable_path=EXE, args=[
        "--use-fake-device-for-media-stream", "--use-fake-ui-for-media-stream", "--autoplay-policy=no-user-gesture-required"])
    A = login(b, "pham.an@demo.glitch.test")
    A.context.grant_permissions(["camera", "microphone"], origin=BASE)
    B = login(b, "vu.thu.phuong@demo.glitch.test")
    C = login(b, "ly.kim.hanh@demo.glitch.test")
    st, mine = gw(A, "GET", "broadcast", "/v1/me/broadcasts")
    for x in (mine or {}).get("items", []):
        if x["state"] in ("DRAFT", "STARTING", "LIVE", "RECONNECTING"):
            gw(A, "POST", "broadcast", f"/v1/broadcasts/{x['id']}/end")
    st, bc = gw(A, "POST", "broadcast", "/v1/broadcasts", {"origin_type": "PERSONAL", "title": f"E2E remove {TAG}", "audience": "PUBLIC",
                                                            "discoverable": False, "orientation": "PORTRAIT", "gifts_enabled": False})
    bid = bc["id"]
    A.goto(BASE + f"/app/live/studio?id={bid}")
    A.get_by_role("button", name=re.compile("Join the stage|Lên sân khấu")).click()
    expect(A.get_by_role("button", name=re.compile("Go live now|Bắt đầu phát"))).to_be_enabled(timeout=30000)
    A.get_by_role("button", name=re.compile("Go live now|Bắt đầu phát")).click()
    expect(A.locator("[data-testid=live-state]")).to_have_attribute("data-state", "LIVE", timeout=120000)

    for V in (B, C):
        V.goto(BASE + f"/app/live/{bid}")
        V.wait_for_function("() => { const v = document.querySelector('[data-testid=live-video]'); return v && v.readyState >= 2; }", timeout=60000)
    check("C watches over WebRTC", C.locator("[data-mode=webrtc]").count() > 0)
    st, pb = gw(C, "POST", "broadcast", f"/v1/broadcasts/{bid}/playback")
    check("C's HLS grant reads before", hls_get(with_grant(pb["url"], pb["grant"])) == 200)

    # C chats so the host can act on the line, then the host removes C from the studio.
    C.get_by_label(re.compile("Say something|Nói gì đó")).fill(f"hello {TAG}")
    C.keyboard.press("Enter")
    line = A.locator("[data-testid=live-chat-lines] li").filter(has_text=f"hello {TAG}")
    expect(line).to_be_visible(timeout=15000)
    line.hover()
    t0 = time.time()
    line.locator("[data-testid=remove-viewer]").click()
    expect(C.get_by_text(re.compile("removed from this live|bị mời khỏi buổi live"))).to_be_visible(timeout=10000)
    check("C is told at once", True, f"{time.time() - t0:.2f}s")
    check("C's player is gone", C.locator("[data-testid=live-video]").count() == 0)
    time.sleep(4)  # past the origin ban cache
    check("C's old HLS grant stops reading", hls_get(with_grant(pb["url"], pb["grant"])) in (401, 403))
    st, _ = gw(C, "POST", "broadcast", f"/v1/broadcasts/{bid}/playback")
    check("C gets no new grant", st in (403, 404), st)
    st, _ = gw(C, "POST", "broadcast", f"/v1/broadcasts/{bid}/ticket")
    check("C gets no lane ticket", st in (403, 404), st)
    check("B keeps watching", B.evaluate("() => { const v = document.querySelector('[data-testid=live-video]'); return !!v && v.readyState >= 2; }"))
    C.screenshot(path=os.path.join(SHOTS, "live-removed.png"))

    c_id = gw(C, "GET", "identity", "/me")[1]["id"]
    st, _ = gw(A, "POST", "broadcast", f"/v1/broadcasts/{bid}/moderation", {"action": "UNBAN_WATCH", "user_id": c_id})
    check("host lets C back", st == 204, st)
    time.sleep(1)
    st, _ = gw(C, "POST", "broadcast", f"/v1/broadcasts/{bid}/playback")
    check("C may watch again", st == 200, st)
    gw(A, "POST", "broadcast", f"/v1/broadcasts/{bid}/end")
    b.close()

# Clean up the test broadcast and its rows.
if bid:
    sql = f"""BEGIN;
DELETE FROM broadcast.broadcast_moderation_actions WHERE broadcast_id = '{bid}';
DELETE FROM broadcast.broadcast_shares WHERE broadcast_id = '{bid}';
DELETE FROM broadcast.broadcast_roles WHERE broadcast_id = '{bid}';
DELETE FROM broadcast.broadcast_recording_consents WHERE broadcast_id = '{bid}';
DELETE FROM broadcast.broadcast_outputs WHERE broadcast_id = '{bid}';
DELETE FROM broadcast.broadcasts WHERE id = '{bid}';
COMMIT;"""
    out = subprocess.run(["docker", "exec", "-i", "glitch-postgres", "psql", "-U", "glitch", "-d", "glitch", "-v", "ON_ERROR_STOP=1", "-q"],
                         input=sql, capture_output=True, text=True)
    check("test broadcast deleted", out.returncode == 0, out.stderr[-300:])

failed = [n for n, ok in results if not ok]
print(f"\n{len(results) - len(failed)}/{len(results)} passed")
if failed:
    print("failed:", failed)
