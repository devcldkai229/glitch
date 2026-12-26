"""E2E community Live channel (GL-ADR-040 origin CHANNEL, web 2026-12-02).

In one community: the owner A creates a LIVE channel. Member B opens it and
sees the empty state; A sees "Go live here", which opens the studio for this
channel. A goes live in the channel (fake camera); B's channel page shows the
broadcast and opens the watch page; a non-member cannot read it (404). The
live ends and the test channel is archived.

  uv run --no-project --with playwright python tools/e2e/scenarios/e2e_channel_live.py
"""
import os
import re
import subprocess
import time

from playwright.sync_api import expect, sync_playwright

exec(open(os.path.join(os.path.dirname(__file__), "e2e_live_phase1.py"), encoding="utf-8").read().split("with sync_playwright() as p:")[0])
SHOTS = os.path.join(os.path.dirname(__file__), "out", "channel-live")
os.makedirs(SHOTS, exist_ok=True)
CID = "01a08233-e564-7ae8-b2a1-f1e36dad4e76"
SLUG = "hoi-deploy-khong-ngu-vinh"

with sync_playwright() as p:
    b = p.chromium.launch(headless=True, executable_path=EXE, args=[
        "--use-fake-device-for-media-stream", "--use-fake-ui-for-media-stream", "--autoplay-policy=no-user-gesture-required"])
    A = login(b, "pham.an@demo.glitch.test")
    B = login(b, "vu.thu.phuong@demo.glitch.test")
    O = login(b, "adolf.textor@demo.glitch.test")
    A.context.grant_permissions(["camera", "microphone"], origin=BASE)
    for pg in (A, B):
        pg.set_viewport_size({"width": 1440, "height": 900})
    st, ch = gw(A, "POST", "community", f"/v1/communities/{CID}/channels", {"name": f"live-e2e-{TAG}", "channel_type": "LIVE"})
    check("owner creates a LIVE channel", st in (200, 201), (st, ch))
    chid = ch["id"]
    url = f"{BASE}/app/communities/{SLUG}/channels/{chid}"
    bid = None
    try:
        # 1. Empty state for a member; "Go live here" for the owner.
        B.goto(url)
        B.add_style_tag(content="nextjs-portal{display:none!important}")
        live_b = B.locator("[data-testid=channel-live]")
        expect(live_b).to_be_visible(timeout=20000)
        check("no 'coming soon' any more", B.get_by_text(re.compile("coming soon|sắp ra mắt", re.I)).count() == 0)
        B.screenshot(path=os.path.join(SHOTS, "empty-member.png"))
        A.goto(url)
        A.add_style_tag(content="nextjs-portal{display:none!important}")
        go = A.locator("[data-testid=channel-go-live]")
        expect(go).to_be_visible(timeout=20000)
        A.screenshot(path=os.path.join(SHOTS, "empty-owner.png"))
        go.click()
        A.wait_for_url(re.compile(r"/app/live/studio\?.*channel=" + chid), timeout=20000)
        check("'Go live here' opens the studio for this channel", True)

        # 2. A goes live in the channel (CHANNEL origin, CHANNEL audience).
        end_mine(A)
        st, bc = gw(A, "POST", "broadcast", "/v1/broadcasts", {"origin_type": "CHANNEL", "channel_id": chid, "title": f"E2E chlive {TAG}",
                                                               "audience": "CHANNEL", "discoverable": False, "orientation": "LANDSCAPE"})
        check("broadcast created in the channel", st in (200, 201) and bc["channel_id"] == chid and bc["community_id"] == CID, (st, bc))
        bid = bc["id"]
        seat_and_start(A, bid)
        check("the channel live is on air", True)

        # 3. B sees it on the channel page and opens the watch page.
        B.goto(url)
        card = B.locator("[data-testid=channel-live-list] a").first
        expect(card).to_be_visible(timeout=30000)
        check("member sees the live in the channel", f"E2E chlive {TAG}" in B.locator("[data-testid=channel-live-list]").inner_text())
        B.screenshot(path=os.path.join(SHOTS, "live-in-channel.png"))
        card.click()
        B.wait_for_url(re.compile(rf"/app/live/{bid}"), timeout=20000)
        check("the card opens the watch page", True)

        # 4. Someone outside the community cannot read it.
        member = sql(f"SELECT count(*) FROM community.community_memberships m JOIN community.communities c ON c.id = m.community_id "
                     f"WHERE m.community_id = '{CID}' AND m.user_id = (SELECT id FROM identity.user_profiles WHERE handle = 'adolf_textor') AND m.status = 'ACTIVE'")
        if member == "0":
            st, _ = gw(O, "GET", "broadcast", f"/v1/broadcasts/{bid}")
            check("a non-member gets 404 for the channel live", st == 404, st)
        else:
            print("SKIP non-member check: the outsider account is a member of this community")
    finally:
        if bid:
            gw(A, "POST", "broadcast", f"/v1/broadcasts/{bid}/end")
        st, _ = gw(A, "POST", "community", f"/v1/channels/{chid}/archive", None, {"If-Match": f'"{ch["version"]}"'})
        check("test channel archived", st in (200, 204), st)
        b.close()

out = subprocess.run(["uv", "run", "--no-project", "python", os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "..", "load", "cleanup.py"), "E2E chlive"], capture_output=True, text=True)
check("test broadcasts deleted", sql(f"SELECT count(*) FROM broadcast.broadcasts WHERE title LIKE 'E2E chlive%'") == "0", out.stdout.strip()[-120:])
failed = [n for n, ok in results if not ok]
print(f"\n{len(results) - len(failed)}/{len(results)} passed")
if failed:
    print("failed:", failed)
