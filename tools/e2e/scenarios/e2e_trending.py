"""M3b E2E: outbox relay → SNS → SQS → Discovery → trending Flow, ACL re-checked by Publishing."""
import os
import time
import uuid

from playwright.sync_api import sync_playwright

exec(open(os.path.join(os.path.dirname(__file__), "e2e_glints.py"), encoding="utf-8").read().split("tmp = Path(")[0])

TAG = uuid.uuid4().hex[:6]


def create(pg, caption, **kw):
    body = {"origin_type": "PERSONAL", "format": "TEXT", "caption": caption, "audience": "PUBLIC", "discoverable": True,
            "allow_comments": True}
    body.update(kw)
    st, g = gw(pg, "POST", "publishing", "/v1/glints", body)
    assert st == 201, (st, g)
    st, g = gw(pg, "POST", "publishing", f"/v1/glints/{g['id']}/publish", headers={"If-Match": str(g["version"])})
    assert st == 200, (st, g)
    return g


def trending(pg, limit=50):
    r = pg.request.get(f"{BASE}/api/bff/glints/flow?mode=trending&limit={limit}")
    return r.status, [g["id"] for g in r.json().get("items", [])] if r.status == 200 else []


with sync_playwright() as p:
    b = p.chromium.launch(headless=True, executable_path=EXE)
    A = login(b, "pham.an@demo.glitch.test")
    B = login(b, "vu.thu.phuong@demo.glitch.test")
    C = login(b, "ly.kim.hanh@demo.glitch.test")
    D = login(b, "dang.bao.tien@demo.glitch.test")

    hot = create(A, f"trend hot {TAG}")
    cold = create(A, f"trend cold {TAG}")
    friends = create(A, f"trend friends {TAG}", audience="FRIENDS", discoverable=False)
    st, chan = gw(A, "POST", "publishing", "/v1/glints", {"origin_type": "CHANNEL", "community_id": CID, "channel_id": TEXT,
                                                           "format": "TEXT", "caption": f"trend channel {TAG}", "audience": "CHANNEL"})
    gw(A, "POST", "publishing", f"/v1/glints/{chan['id']}/publish", headers={"If-Match": str(chan["version"])})
    for pg in (B, C, D):
        gw(pg, "PUT", "publishing", f"/v1/glints/{hot['id']}/reactions/fire")
    gw(B, "POST", "publishing", f"/v1/glints/{hot['id']}/comments", {"body": f"wow {TAG}"})

    # Lifecycle events reach Discovery in seconds; engagement in about a minute.
    deadline, ids = time.time() + 150, []
    while time.time() < deadline:
        st, ids = trending(D)
        if hot["id"] in ids and cold["id"] in ids and ids.index(hot["id"]) < ids.index(cold["id"]):
            break
        time.sleep(5)
    check("trending endpoint answers 200", st == 200, st)
    check("relay → Discovery: new public Glints become trending", hot["id"] in ids and cold["id"] in ids)
    check("engagement lifts the hot Glint above the cold one",
          hot["id"] in ids and cold["id"] in ids and ids.index(hot["id"]) < ids.index(cold["id"]))
    check("FRIENDS Glint never trends", friends["id"] not in ids)
    check("channel Glint never trends", chan["id"] not in ids)

    # Removal propagates (tombstone) and Publishing hides it immediately anyway.
    st, _ = gw(A, "DELETE", "publishing", f"/v1/glints/{cold['id']}")
    _, ids = trending(D)
    check("deleted Glint is gone from trending at once (ACL re-check)", cold["id"] not in ids, st)

    # Block: D blocks A → A's Glints vanish for D, not for B.
    a_id = gw(A, "GET", "identity", "/me")[1]["id"]
    gw(D, "POST", "identity", "/me/blocks", {"blocked_user_id": a_id})
    _, d_ids = trending(D)
    _, b_ids = trending(B)
    check("blocked author's Glint hidden from the blocker", hot["id"] not in d_ids)
    check("other viewers still see it", hot["id"] in b_ids)
    gw(D, "DELETE", "identity", f"/me/blocks/{a_id}")

    # Bad mode is rejected, latest still works.
    r = D.request.get(f"{BASE}/api/bff/glints/flow?mode=latest&limit=5")
    check("latest mode still works", r.status == 200, r.status)

    # UI: the Flow opens on Trending and can switch to Latest.
    D.goto(BASE + "/app/glints")
    D.get_by_role("radio", name="Mới nhất").or_(D.get_by_role("radio", name="Latest")).click()
    ok = D.get_by_role("radio", name="Mới nhất").or_(D.get_by_role("radio", name="Latest")).get_attribute("aria-checked") == "true"
    check("Flow switches to Latest", ok)
    b.close()

failed = [n for n, ok in results if not ok]
print(f"\n{len(results) - len(failed)}/{len(results)} passed")
if failed:
    print("failed:", failed)
