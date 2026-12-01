"""E2E: a LEGENDARY gift sent to one live is announced on every live: a
viewer of ANOTHER broadcast (and that broadcast's host in the studio) sees
the banner with the sender's name and the gift; a click opens the live that
received it. An ordinary gift shows no banner. Test broadcasts are deleted."""
import os
import re
import subprocess
import time
import uuid

from playwright.sync_api import expect, sync_playwright

exec(open(os.path.join(os.path.dirname(__file__), "e2e_glints.py"), encoding="utf-8").read().split("tmp = Path(")[0])
SHOTS = os.path.join(os.path.dirname(__file__), "glints-ui")
TAG = uuid.uuid4().hex[:5]
SENDER = os.environ.get("SENDER", "")


def go_live(pg, title):
    st, mine = gw(pg, "GET", "broadcast", "/v1/me/broadcasts")
    for x in (mine or {}).get("items", []):
        if x["state"] in ("DRAFT", "STARTING", "LIVE", "RECONNECTING"):
            gw(pg, "POST", "broadcast", f"/v1/broadcasts/{x['id']}/end")
    st, bc = gw(pg, "POST", "broadcast", "/v1/broadcasts", {"origin_type": "PERSONAL", "title": title, "audience": "PUBLIC",
                                                             "discoverable": False, "orientation": "PORTRAIT", "gifts_enabled": True})
    pg.goto(BASE + f"/app/live/studio?id={bc['id']}")
    pg.get_by_role("button", name=re.compile("Join the stage|Lên sân khấu")).click()
    expect(pg.get_by_role("button", name=re.compile("Go live now|Bắt đầu phát"))).to_be_enabled(timeout=60000)
    pg.get_by_role("button", name=re.compile("Go live now|Bắt đầu phát")).click()
    expect(pg.locator("[data-testid=live-state]")).to_have_attribute("data-state", "LIVE", timeout=120000)
    return bc["id"]


ids = []
with sync_playwright() as p:
    b = p.chromium.launch(headless=True, executable_path=EXE, args=[
        "--use-fake-device-for-media-stream", "--use-fake-ui-for-media-stream", "--autoplay-policy=no-user-gesture-required"])
    H1 = login(b, "adolf.textor@demo.glitch.test")
    H2 = login(b, "vu.thu.phuong@demo.glitch.test")
    for H in (H1, H2):
        H.context.grant_permissions(["camera", "microphone"], origin=BASE)
    V = login(b, "ly.kim.hanh@demo.glitch.test")
    S2 = login(b, "le.cong.lam@demo.glitch.test")  # ordinary gift
    S = login(b, SENDER)  # a demo account with today's grant unclaimed: the LEGENDARY gift
    room1 = go_live(H1, f"E2E legendary one {TAG}")
    room2 = go_live(H2, f"E2E legendary two {TAG}")
    ids = [room1, room2]
    V.set_viewport_size({"width": 1400, "height": 900})
    V.goto(BASE + f"/app/live/{room2}")
    V.wait_for_function("() => { const v = document.querySelector('[data-testid=live-video]'); return v && v.readyState >= 2; }", timeout=60000)
    V.wait_for_timeout(1500)  # lane socket up

    st, gifts = gw(S, "GET", "commerce", "/v1/gifts")
    items = gifts["items"]
    legendary = next(g for g in items if g.get("rarity") == "LEGENDARY" and g["price"] <= 100)
    common = next(g for g in items if g.get("rarity") == "COMMON")
    check("the catalog says which gifts are LEGENDARY", legendary is not None, legendary["sku"])
    st, w = gw(S, "POST", "commerce", "/v1/wallet/daily-grant")
    st, me = gw(S, "GET", "identity", "/me")
    sender_name = me.get("display_name") or me.get("displayName")

    # An ordinary gift to room 1: nothing on room 2.
    st, _ = gw(S2, "POST", "commerce", f"/v1/broadcasts/{room1}/gifts", {"gift_id": common["id"], "quantity": 1}, {"Idempotency-Key": f"legend-common-{TAG}"})
    V.wait_for_timeout(2500)
    check("an ordinary gift is not announced on other lives", st == 201 and V.locator("[data-testid=legendary-banner]").count() == 0, st)

    # A LEGENDARY gift to room 1: the banner shows on room 2 and in room 2's studio.
    t0 = time.time()
    st, rc = gw(S, "POST", "commerce", f"/v1/broadcasts/{room1}/gifts", {"gift_id": legendary["id"], "quantity": 1}, {"Idempotency-Key": f"legend-gift-{TAG}"})
    check("LEGENDARY gift sent", st == 201, (st, rc))
    banner = V.locator("[data-testid=legendary-banner]")
    expect(banner).to_be_visible(timeout=10000)
    check("a viewer of another live sees the banner", banner.get_attribute("data-broadcast") == room1, f"{time.time() - t0:.2f}s")
    text = V.locator("[data-testid=legendary-text]")
    expect(text).to_contain_text(re.compile(re.escape(sender_name)), timeout=8000)
    gift_name = legendary["name"]["vi"]
    check("the line names the sender and the gift", gift_name in text.inner_text() or legendary["name"]["en"] in text.inner_text(), text.inner_text())
    check("names are embossed", V.locator("[data-testid=legendary-text] .legendary-name").count() == 1
          and V.locator("[data-testid=legendary-text] .legendary-gift").count() == 1)
    x1 = text.bounding_box()["x"]
    V.wait_for_timeout(700)
    check("the line runs across the banner", abs(text.bounding_box()["x"] - x1) > 20, (round(x1), round(text.bounding_box()["x"])))
    V.screenshot(path=os.path.join(SHOTS, "legendary-banner.png"), clip=dict(x=0, y=60, width=1400, height=560))
    expect(H2.locator("[data-testid=legendary-banner]")).to_be_visible(timeout=10000)
    check("the host of another live sees it in the studio", True)

    banner.click()
    V.wait_for_url(re.compile(rf"/app/live/{room1}"), timeout=15000)
    check("a click opens the live that received the gift", True, V.url.split("/app/")[-1])
    for H in (H1, H2):
        pass
    gw(H1, "POST", "broadcast", f"/v1/broadcasts/{room1}/end")
    gw(H2, "POST", "broadcast", f"/v1/broadcasts/{room2}/end")
    b.close()

if ids:
    out = subprocess.run(["uv", "run", "--no-project", "python", os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "..", "load", "cleanup.py"), "E2E legendary"],
                         capture_output=True, text=True)
    left = subprocess.run(["docker", "exec", "glitch-postgres", "psql", "-U", "glitch", "-d", "glitch", "-tAc",
                           "SELECT count(*) FROM broadcast.broadcasts WHERE title LIKE 'E2E legendary%'"], capture_output=True, text=True).stdout.strip()
    check("test broadcasts deleted", left == "0", (out.stdout.strip(), left))

failed = [n for n, ok in results if not ok]
print(f"\n{len(results) - len(failed)}/{len(results)} passed")
if failed:
    print("failed:", failed)
