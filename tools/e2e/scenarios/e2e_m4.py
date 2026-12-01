"""M4 E2E: Relay / Remix (grants, depth, ACL), Signals, Drop-In, Follow + Following Flow, Collab / Trail."""
import os
import re
import time
import uuid
from datetime import datetime, timedelta, timezone

from playwright.sync_api import expect, sync_playwright

exec(open(os.path.join(os.path.dirname(__file__), "e2e_glints.py"), encoding="utf-8").read().split("tmp = Path(")[0])

TAG = uuid.uuid4().hex[:6]
VOICE = os.environ.get("VOICE_CHANNEL", "")


def create(pg, caption, publish=True, **kw):
    body = {"origin_type": "PERSONAL", "format": "TEXT", "caption": caption, "audience": "PUBLIC", "discoverable": True,
            "allow_comments": True, "publish": publish}
    body.update(kw)
    return gw(pg, "POST", "publishing", "/v1/glints", body)


def bff(pg, path):
    r = pg.request.get(f"{BASE}/api/bff/glints/{path}")
    try:
        return r.status, r.json()
    except Exception:  # noqa: BLE001
        return r.status, None


with sync_playwright() as p:
    b = p.chromium.launch(headless=True, executable_path=EXE)
    A = login(b, "pham.an@demo.glitch.test")
    B = login(b, "vu.thu.phuong@demo.glitch.test")
    C = login(b, "ly.kim.hanh@demo.glitch.test")
    D = login(b, "dang.bao.tien@demo.glitch.test")
    ids = {n: gw(pg, "GET", "identity", "/me")[1]["id"] for n, pg in (("A", A), ("B", B), ("C", C), ("D", D))}
    handles = {n: gw(pg, "GET", "identity", "/me")[1].get("handle") for n, pg in (("A", A), ("B", B))}
    # Clean graph for follows (idempotent).
    for x in (B, D):
        gw(x, "DELETE", "identity", f"/me/follows/{ids['A']}")

    # --- Relay / Remix -------------------------------------------------------
    st, closed = create(A, f"m4 closed {TAG}")
    st2, _ = create(B, f"m4 relay closed {TAG}", parent_glint_id=closed["id"])
    check("relay refused when the author does not allow relays", st2 == 403, st2)

    st, root = create(A, f"m4 root {TAG}", allow_relay=True, allow_remix=True)
    check("root with relay + remix grants", st == 201 and root["allow_relay"] and root["allow_remix"], st)
    st, relay = create(B, f"m4 relay {TAG}", parent_glint_id=root["id"])
    check("relay created with depth 1 and root link",
          st == 201 and relay["parent_glint_id"] == root["id"] and relay["root_glint_id"] == root["id"] and relay["relay_depth"] == 1, st)
    st, remix = create(C, f"m4 remix {TAG}", parent_glint_id=root["id"], relay_kind="REMIX")
    check("remix created", st == 201 and remix["relay_kind"] == "REMIX", st)
    st, d = bff(D, f"glints/{relay['id']}")
    check("relay detail embeds the visible parent", st == 200 and d["glint"]["parent"] and d["glint"]["parent"]["id"] == root["id"], st)
    st, page = bff(D, f"glints/{root['id']}/relays?limit=10")
    got = {g["id"] for g in page.get("items", [])} if st == 200 else set()
    check("relays list shows both answers", relay["id"] in got and remix["id"] in got, st)

    # Depth: a chain of 5 links from the root; the 6th is refused.
    # Build a clean chain from root with allow_relay on every link.
    cur, depth_ok = root, True
    for i in range(5):
        st, cur = create(B if i % 2 == 0 else C, f"m4 deep {i} {TAG}", parent_glint_id=cur["id"], allow_relay=True)
        depth_ok = depth_ok and st == 201
    st, _ = create(A, f"m4 too deep {TAG}", parent_glint_id=cur["id"])
    check("relay chain stops at depth 5", depth_ok and st == 400, st)

    # Withdrawing the remix grant hides the remix (not the plain relay).
    st, _ = gw(A, "PATCH", "publishing", f"/v1/glints/{root['id']}", {"allow_remix": False}, headers={"If-Match": str(root["version"])})
    s1, _ = bff(D, f"glints/{remix['id']}")
    s2, _ = bff(D, f"glints/{relay['id']}")
    s3, _ = bff(C, f"glints/{remix['id']}")
    check("revoked remix grant hides the remix from others, keeps the relay", st == 200 and s1 == 404 and s2 == 200, f"{st} {s1} {s2}")
    check("the remix author still sees their own remix", s3 == 200, s3)

    # A private parent: the relay shows no parent metadata.
    st, priv = create(A, f"m4 private {TAG}", audience="ONLY_ME", discoverable=False, allow_relay=True)
    st, own = create(A, f"m4 own relay of private {TAG}", parent_glint_id=priv["id"])
    st, d = bff(D, f"glints/{own['id']}")
    check("relay of a private parent: parent hidden, marked unavailable",
          st == 200 and d["glint"]["parent"] is None and d["glint"]["parent_unavailable"] is True, st)
    st, _ = bff(D, f"glints/{priv['id']}/relays")
    check("relays of an invisible Glint are 404", st == 404, st)

    # --- Signals -------------------------------------------------------------
    exp = (datetime.now(timezone.utc) + timedelta(hours=24)).isoformat()
    st, sig = create(A, f"m4 signal {TAG}", expires_at=exp)
    check("signal published with expires_at", st == 201 and sig["expires_at"], st)
    bad = (datetime.now(timezone.utc) + timedelta(minutes=10)).isoformat()
    st, _ = create(A, f"m4 signal short {TAG}", expires_at=bad)
    check("signal shorter than 1 h refused", st == 400, st)

    # --- Drop-In -------------------------------------------------------------
    st, _ = create(A, f"m4 cta personal {TAG}", cta={"type": "VOICE_CHANNEL", "target_id": TEXT})
    check("personal Glint cannot carry a Drop-In", st == 400, st)
    if VOICE:
        st, cta = create(A, f"m4 cta {TAG}", origin_type="COMMUNITY", community_id=CID, audience="MEMBERS", discoverable=False,
                         cta={"type": "VOICE_CHANNEL", "target_id": VOICE})
        check("community Glint with a voice Drop-In", st == 201 and cta["cta"]["target_id"] == VOICE, st)
        st, _ = create(D, f"m4 cta outsider {TAG}", origin_type="COMMUNITY", community_id=CID, audience="MEMBERS",
                       cta={"type": "VOICE_CHANNEL", "target_id": VOICE})
        check("outsider cannot post a Drop-In into the community", st == 403, st)

    # --- Follow + Following Flow ---------------------------------------------
    st, fol = create(A, f"m4 followers only {TAG}", audience="FOLLOWERS", discoverable=False)
    st, page = bff(B, "flow?mode=following&limit=20")
    check("no follow → following flow empty of A", st == 200 and fol["id"] not in [g["id"] for g in page["items"]], st)
    st, _ = gw(B, "POST", "identity", "/me/follows", {"user_id": ids["A"]})
    check("B follows A", st in (200, 201), st)
    time.sleep(31)  # Publishing caches followee lists for 30 s
    st, page = bff(B, "flow?mode=following&limit=20")
    check("following flow shows A's FOLLOWERS Glint", st == 200 and fol["id"] in [g["id"] for g in page["items"]], st)
    st, _ = bff(D, f"glints/{fol['id']}")
    check("non-follower cannot read the FOLLOWERS Glint", st == 404, st)

    # --- Collections ---------------------------------------------------------
    st, trail = gw(A, "POST", "publishing", "/v1/collections", {"kind": "TRAIL", "title": f"Build log {TAG}", "visibility": "PUBLIC"})
    check("trail created", st == 201 and trail["role"] == "OWNER", st)
    st, _ = gw(A, "POST", "publishing", f"/v1/collections/{trail['id']}/items", {"glint_id": root["id"], "milestone": "Prototype"})
    st2, _ = gw(A, "POST", "publishing", f"/v1/collections/{trail['id']}/items", {"glint_id": priv["id"]})
    check("owner adds own Glints to the trail", st == 204 and st2 == 204, f"{st} {st2}")
    st, _ = gw(A, "POST", "publishing", f"/v1/collections/{trail['id']}/items", {"glint_id": relay["id"]})
    check("someone else's Glint cannot be added", st == 404, st)
    st, view = bff(D, f"collections/{trail['id']}")
    items = [i["glint"]["id"] for i in view.get("items", [])] if st == 200 else []
    check("outsider sees the public trail without the private item", st == 200 and root["id"] in items and priv["id"] not in items, st)
    check("milestone kept", st == 200 and view["items"][0]["milestone"] == "Prototype")

    st, collab = gw(A, "POST", "publishing", "/v1/collections", {"kind": "COLLAB", "title": f"Robots {TAG}", "visibility": "ONLY_ME"})
    st, _ = bff(D, f"collections/{collab['id']}")
    check("ONLY_ME collab hidden from outsiders", st == 404, st)
    st, _ = gw(A, "POST", "publishing", f"/v1/collections/{collab['id']}/contributors", {"user_id": ids["B"]})
    check("owner invites B", st == 204, st)
    st, mine = bff(B, "me/collections")
    check("B sees the invitation", st == 200 and collab["id"] in [c["id"] for c in mine["invites"]], st)
    st, _ = gw(B, "POST", "publishing", f"/v1/collections/{collab['id']}/items", {"glint_id": relay["id"]})
    check("invitee cannot add before accepting", st == 403, st)
    gw(B, "POST", "publishing", f"/v1/collections/{collab['id']}/invitation", {"accept": True})
    st, _ = gw(B, "POST", "publishing", f"/v1/collections/{collab['id']}/items", {"glint_id": relay["id"]})
    check("contributor adds own Glint (pending)", st == 204, st)
    st, v = bff(A, f"collections/{collab['id']}")
    check("owner sees the pending item", st == 200 and v["items"] and v["items"][0]["state"] == "PENDING", st)
    st, _ = gw(B, "DELETE", "publishing", f"/v1/collections/{collab['id']}")
    check("contributor cannot delete the collab", st == 404, st)
    gw(A, "PATCH", "publishing", f"/v1/collections/{collab['id']}/items/{relay['id']}", {"approve": True})
    st, _ = gw(B, "DELETE", "publishing", f"/v1/collections/{collab['id']}/contributors/me")
    st2, v = bff(A, f"collections/{collab['id']}")
    check("leaving takes the contributor's items", st == 204 and st2 == 200 and not v["items"], f"{st} {st2}")

    # --- UI -------------------------------------------------------------------
    def ui_relay_composer():
        B.goto(BASE + f"/app/glints/{relay['id']}")
        card = B.locator("article").first
        expect(card).to_be_visible(timeout=20000)
        expect(B.get_by_text(re.compile(rf"m4 root {TAG}")).first).to_be_visible(timeout=20000)
    try:
        ui_relay_composer()
        check("UI: relay card shows the parent", True)
    except Exception as e:  # noqa: BLE001
        check("UI: relay card shows the parent", False, str(e)[:120])

    def ui_follow():
        D.goto(BASE + f"/app/u/{handles['A']}")
        btn = D.get_by_role("button", name=re.compile("^(Follow|Theo dõi)$"))
        expect(btn).to_be_visible(timeout=20000)
        btn.click()
        expect(D.get_by_role("button", name=re.compile("Following|Đang theo dõi"))).to_be_visible(timeout=20000)
        D.get_by_role("button", name=re.compile("Following|Đang theo dõi")).click()
        expect(D.get_by_role("button", name=re.compile("^(Follow|Theo dõi)$"))).to_be_visible(timeout=20000)
    try:
        ui_follow()
        check("UI: follow / unfollow on a profile", True)
    except Exception as e:  # noqa: BLE001
        check("UI: follow / unfollow on a profile", False, str(e)[:120])

    def ui_collections():
        A.goto(BASE + f"/app/glints/collections/{trail['id']}")
        expect(A.get_by_role("heading", name=f"Build log {TAG}")).to_be_visible(timeout=20000)
        expect(A.get_by_text("Prototype").first).to_be_visible()
        A.screenshot(path=os.path.join(os.path.dirname(__file__), "glints-ui", "trail.png"))
        A.goto(BASE + "/app/glints/collections")
        expect(A.get_by_text(f"Robots {TAG}")).to_be_visible(timeout=20000)
    try:
        ui_collections()
        check("UI: trail page and collections home", True)
    except Exception as e:  # noqa: BLE001
        check("UI: trail page and collections home", False, str(e)[:120])

    gw(B, "DELETE", "identity", f"/me/follows/{ids['A']}")
    b.close()

failed = [n for n, ok in results if not ok]
print(f"\n{len(results) - len(failed)}/{len(results)} passed")
if failed:
    print("failed:", failed)
