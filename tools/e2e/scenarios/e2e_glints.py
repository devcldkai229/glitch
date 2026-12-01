"""Glints M2 E2E (GL-ADR-038/039): three real accounts through the BFF.

A = pham.an (owner of the demo community, MANAGE_GLINTS)
B = vu.thu.phuong (member)
C = ly.kim.hanh (not necessarily a member; used as an outsider where checked)
"""
import os
import subprocess
import tempfile
import time
import uuid
from pathlib import Path

from playwright.sync_api import sync_playwright

EXE = str(sorted((Path.home() / "AppData/Local/ms-playwright").glob("chromium-*/chrome-win64/chrome.exe"))[-1])
BASE = os.environ.get("BASE", "http://localhost:3000")
PW = os.environ["WS_PASSWORD"]
CID = "01a08233-e564-7ae8-b2a1-f1e36dad4e76"
TEXT = "01a1019f-aa40-7fe5-9bfe-fe23a75a6685"
results = []


def check(name, ok, extra=""):
    results.append((name, bool(ok)))
    print(("PASS " if ok else "FAIL ") + name + (f"  {extra}" if extra else ""), flush=True)


def login(b, email):
    ctx = b.new_context(viewport={"width": 1280, "height": 800})
    pg = ctx.new_page()
    pg.goto(BASE + "/login")
    pg.get_by_role("button", name="Continue with email").click()
    pg.fill("#login-email", email)
    pg.fill("#login-password", PW)
    pg.locator("form").get_by_role("button", name="Sign in", exact=False).last.click()
    pg.wait_for_url(lambda u: "/login" not in u, timeout=30000)
    return pg


def gw(pg, method, svc, path, body=None, headers=None):
    h = {"Origin": BASE, "Content-Type": "application/json"}
    h.update(headers or {})
    r = pg.request.fetch(f"{BASE}/api/gw/{svc}{path}", method=method, data=body, headers=h)
    try:
        return r.status, r.json()
    except Exception:  # noqa: BLE001
        return r.status, None


def upload(pg, path, ctype):
    data = Path(path).read_bytes()
    st, it = gw(pg, "POST", "publishing", "/v1/uploads", {"content_type": ctype, "size": len(data)})
    if st != 201:
        return None, f"intent {st} {it}"
    r = pg.request.fetch(it["upload_url"], method="PUT", data=data, headers={"Content-Type": ctype})
    if r.status // 100 != 2:
        return None, f"put {r.status}"
    st, a = gw(pg, "POST", "publishing", f"/v1/uploads/{it['asset_id']}/complete")
    return (it["asset_id"] if st == 200 else None), f"complete {st} {a}"


def wait_published(pg, gid, timeout=120):
    end = time.time() + timeout
    g = None
    while time.time() < end:
        st, g = gw(pg, "GET", "publishing", f"/v1/glints/{gid}")
        if st == 200 and g["state"] in ("PUBLISHED", "FAILED_PROCESSING"):
            return g
        time.sleep(1.5)
    return g


tmp = Path(tempfile.mkdtemp(prefix="glint-e2e-"))
png, mp4 = tmp / "photo.png", tmp / "clip.mp4"
subprocess.run(["ffmpeg", "-loglevel", "error", "-y", "-f", "lavfi", "-i", "testsrc2=size=1600x900:rate=1", "-frames:v", "1", str(png)], check=True)
subprocess.run(["ffmpeg", "-loglevel", "error", "-y", "-f", "lavfi", "-i", "testsrc2=size=1280x720:rate=30", "-f", "lavfi", "-i", "sine=frequency=440",
                "-t", "3", "-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", "aac", "-shortest", str(mp4)], check=True)

with sync_playwright() as p:
    b = p.chromium.launch(headless=True, executable_path=EXE)
    A = login(b, "pham.an@demo.glitch.test")
    B = login(b, "vu.thu.phuong@demo.glitch.test")
    C = login(b, "ly.kim.hanh@demo.glitch.test")
    D = login(b, "dang.bao.tien@demo.glitch.test")  # not a member of the demo community
    ids = {}
    for name, pg in (("A", A), ("B", B), ("C", C), ("D", D)):
        st, me = gw(pg, "GET", "identity", "/me")
        ids[name] = me["id"]
    # Clean slate for the graph parts (idempotent removals).
    gw(B, "DELETE", "identity", f"/me/follows/{ids['A']}")
    gw(C, "DELETE", "identity", f"/me/blocks/{ids['A']}")

    st, _ = gw(b.new_context().new_page(), "GET", "publishing", "/v1/flow")
    check("no session -> 401", st == 401, f"{st}")

    # 1. Personal PUBLIC text, published at once.
    st, pub = gw(A, "POST", "publishing", "/v1/glints", {"origin_type": "PERSONAL", "format": "TEXT", "caption": "Xin chào Glint 👋",
                                                          "audience": "PUBLIC", "discoverable": True, "topics": ["#Robotics"], "publish": True})
    check("A publishes a PUBLIC text Glint", st == 201 and pub["state"] == "PUBLISHED" and pub["topics"] == ["robotics"], f"{st} {pub and pub.get('state')}")
    st, g = gw(C, "GET", "publishing", f"/v1/glints/{pub['id']}")
    check("C sees the PUBLIC Glint", st == 200)
    st, flow = gw(B, "GET", "publishing", "/v1/flow?limit=20")
    check("discoverable Glint is in B's Flow", st == 200 and any(x["id"] == pub["id"] for x in flow["items"]))

    # 2. FOLLOWERS needs an accepted follow (GL-ADR-039).
    st, fol = gw(A, "POST", "publishing", "/v1/glints", {"origin_type": "PERSONAL", "format": "TEXT", "caption": "Chỉ người theo dõi", "audience": "FOLLOWERS", "publish": True})
    st, _ = gw(B, "GET", "publishing", f"/v1/glints/{fol['id']}")
    check("B (not following) gets 404 on a FOLLOWERS Glint", st == 404, f"{st}")
    st, f = gw(B, "POST", "identity", "/me/follows", {"user_id": ids["A"]})
    check("B follows A", st == 200 and f["outcome"] in ("FOLLOWED", "ALREADY_FOLLOWING", "REQUESTED"), f"{st} {f}")
    if f and f.get("outcome") == "REQUESTED":
        gw(A, "POST", "identity", f"/me/followers/{ids['B']}/accept")
    st, _ = gw(B, "GET", "publishing", f"/v1/glints/{fol['id']}")
    check("B (follower) now sees it", st == 200, f"{st}")
    st, prof = gw(B, "GET", "publishing", f"/v1/users/{ids['A']}/glints?limit=50")
    check("A's profile list for B includes FOLLOWERS", st == 200 and any(x["id"] == fol["id"] for x in prof["items"]))
    st, prof = gw(C, "GET", "publishing", f"/v1/users/{ids['A']}/glints?limit=50")
    check("A's profile list for C hides FOLLOWERS", st == 200 and not any(x["id"] == fol["id"] for x in prof["items"]) and any(x["id"] == pub["id"] for x in prof["items"]))
    st, stats = gw(A, "GET", "identity", "/me/follow-stats")
    check("A's follower count >= 1", st == 200 and stats["followers_count"] >= 1, f"{stats}")

    # 3. ONLY_ME.
    st, me_only = gw(A, "POST", "publishing", "/v1/glints", {"origin_type": "PERSONAL", "format": "TEXT", "caption": "riêng tôi", "audience": "ONLY_ME", "publish": True})
    st, _ = gw(B, "GET", "publishing", f"/v1/glints/{me_only['id']}")
    check("ONLY_ME stays private (404 for a follower)", st == 404)

    # 4. Photo through quarantine -> scan -> transcode.
    aid, info = upload(A, png, "image/png")
    check("A uploads a photo (presigned PUT + complete)", aid is not None, info)
    st, ph = gw(A, "POST", "publishing", "/v1/glints", {"origin_type": "PERSONAL", "format": "PHOTO", "caption": "Ảnh test",
                                                         "audience": "PUBLIC", "media": [{"asset_id": aid, "alt_text": "test pattern"}], "publish": True})
    check("photo Glint waits for media", st == 201 and ph["state"] in ("PROCESSING", "PUBLISHED"), f"{st} {ph and ph.get('state')}")
    ph = wait_published(A, ph["id"])
    urls = ph["media"][0]["urls"] if ph else {}
    check("photo published with display + thumb renditions", ph and ph["state"] == "PUBLISHED" and "display" in urls and "thumb" in urls, f"{ph and ph['state']} {list(urls)}")
    if "display" in urls:
        r = B.request.get(urls["display"])
        check("photo rendition downloads as JPEG", r.status == 200 and r.headers.get("content-type", "").startswith("image/jpeg"), f"{r.status}")
        check("rendition was resized to <= 2048 wide", (ph["media"][0]["width"] or 0) <= 2048)

    # 5. Video.
    vid, info = upload(A, mp4, "video/mp4")
    check("A uploads a video", vid is not None, info)
    st, vg = gw(A, "POST", "publishing", "/v1/glints", {"origin_type": "PERSONAL", "format": "VIDEO", "caption": "Video test",
                                                         "audience": "PUBLIC", "media": [{"asset_id": vid}], "publish": True})
    vg = wait_published(A, vg["id"], 180)
    vurls = vg["media"][0]["urls"] if vg else {}
    check("video published with 720p + 360p + poster", vg and vg["state"] == "PUBLISHED" and {"720p", "360p"} <= set(vurls) and vg["media"][0]["poster_url"], f"{vg and vg['state']} {list(vurls)}")
    if "720p" in vurls:
        r = B.request.get(vurls["720p"], headers={"Range": "bytes=0-1023"})
        check("video rendition serves byte ranges", r.status in (200, 206) and "video/mp4" in r.headers.get("content-type", ""), f"{r.status}")

    # 6. Wrong file type: an SVG declared as PNG is rejected by the scanner.
    svg = tmp / "evil.png"
    svg.write_text('<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>')
    bad, info = upload(A, svg, "image/png")
    end = time.time() + 60
    state = None
    while bad and time.time() < end:
        st, a = gw(A, "GET", "publishing", f"/v1/uploads/{bad}")
        state = a and a["state"]
        if state in ("REJECTED", "FAILED", "READY"):
            break
        time.sleep(1)
    check("SVG disguised as PNG is REJECTED", state == "REJECTED", f"{state}")

    # 7. Channel Glint: B posts in a channel; the server resolves the community.
    st, chg = gw(B, "POST", "publishing", "/v1/glints", {"origin_type": "CHANNEL", "channel_id": TEXT, "format": "TEXT",
                                                          "caption": "Từ kênh text", "publish": True})
    check("B publishes a CHANNEL Glint", st == 201 and chg["community_id"] == CID and chg["audience"] == "CHANNEL", f"{st} {chg}")
    st, _ = gw(B, "POST", "publishing", "/v1/glints", {"origin_type": "CHANNEL", "channel_id": TEXT, "community_id": str(uuid.uuid4()),
                                                        "format": "TEXT", "caption": "spoof"})
    check("spoofed community on a channel Glint -> 400", st == 400, f"{st}")
    st, _ = gw(B, "POST", "publishing", "/v1/glints", {"origin_type": "CHANNEL", "channel_id": TEXT, "format": "TEXT", "caption": "x", "audience": "PUBLIC"})
    check("a channel Glint cannot be PUBLIC -> 400", st == 400, f"{st}")
    st, lst = gw(A, "GET", "publishing", f"/v1/channels/{TEXT}/glints")
    check("A sees it in the channel's Glints tab", st == 200 and any(x["id"] == chg["id"] for x in lst["items"]))
    st, _ = gw(D, "GET", "publishing", f"/v1/glints/{chg['id']}")
    check("outsider D cannot read the channel Glint (404)", st == 404, f"{st}")
    st, _ = gw(D, "GET", "publishing", f"/v1/channels/{TEXT}/glints")
    check("outsider D cannot list the channel (404)", st == 404, f"{st}")
    st, _ = gw(D, "PUT", "publishing", f"/v1/glints/{chg['id']}/reactions/like")
    check("outsider D cannot react to it (404)", st == 404, f"{st}")
    st, _ = gw(D, "POST", "publishing", "/v1/glints", {"origin_type": "CHANNEL", "channel_id": TEXT, "format": "TEXT", "caption": "x"})
    check("outsider D cannot post in the channel (403)", st == 403, f"{st}")

    # 8. Feature on the community: only MANAGE_GLINTS.
    st, _ = gw(B, "PUT", "publishing", f"/v1/communities/{CID}/featured/{chg['id']}", {"rank": 0})
    check("B (no MANAGE_GLINTS) cannot feature -> 403", st == 403, f"{st}")
    st, pl = gw(A, "PUT", "publishing", f"/v1/communities/{CID}/featured/{chg['id']}", {"rank": 0})
    check("A features B's channel Glint on the community", st == 200, f"{st} {pl}")
    st, news = gw(B, "GET", "publishing", f"/v1/communities/{CID}/glints")
    check("community News shows it pinned (with its channel)", st == 200 and any(x["id"] == chg["id"] and x["channel_id"] == TEXT for x in news["pinned"]))
    st, dnews = gw(D, "GET", "publishing", f"/v1/communities/{CID}/glints")
    check("the pin never shows the channel Glint to an outsider", st in (200, 404) and (st == 404 or not any(x["id"] == chg["id"] for x in dnews["pinned"])), f"{st}")
    st, _ = gw(A, "PUT", "publishing", f"/v1/communities/{CID}/featured/{pub['id']}")
    check("a personal Glint cannot be featured on a community -> 400", st == 400, f"{st}")

    # 9. Interactions.
    st, r = gw(B, "PUT", "publishing", f"/v1/glints/{pub['id']}/reactions/fire")
    st2, r2 = gw(B, "PUT", "publishing", f"/v1/glints/{pub['id']}/reactions/fire")
    check("reaction counts once", st == 200 and r2["reaction_count"] == r["reaction_count"], f"{r} {r2}")
    st, _ = gw(B, "PUT", "publishing", f"/v1/glints/{me_only['id']}/reactions/like")
    check("cannot react to an invisible Glint (404)", st == 404, f"{st}")
    st, cm = gw(B, "POST", "publishing", f"/v1/glints/{pub['id']}/comments", {"body": "Hay quá!"})
    st2, rep = gw(A, "POST", "publishing", f"/v1/glints/{pub['id']}/comments", {"body": "Cảm ơn", "parent_id": cm["id"]})
    st3, deep = gw(B, "POST", "publishing", f"/v1/glints/{pub['id']}/comments", {"body": "sâu", "parent_id": rep["id"]})
    check("comment + reply ok, reply-to-reply refused", st == 201 and st2 == 201 and st3 == 400, f"{st} {st2} {st3}")
    st, cl = gw(C, "GET", "publishing", f"/v1/glints/{pub['id']}/comments")
    check("C reads the comments", st == 200 and any(x["id"] == cm["id"] for x in cl["items"]))
    st, _ = gw(C, "DELETE", "publishing", f"/v1/comments/{cm['id']}")
    check("C cannot delete B's comment -> 403", st == 403, f"{st}")
    st, _ = gw(A, "DELETE", "publishing", f"/v1/comments/{cm['id']}")
    check("the Glint author removes a comment", st == 204, f"{st}")
    st, _ = gw(B, "PUT", "publishing", f"/v1/glints/{pub['id']}/bookmark")
    st, bm = gw(B, "GET", "publishing", "/v1/me/bookmarks")
    check("bookmark is private and listed", st == 200 and any(x["id"] == pub["id"] for x in bm["items"]))

    # 10. Poll.
    st, poll = gw(A, "POST", "publishing", "/v1/glints", {"origin_type": "PERSONAL", "format": "POLL", "caption": "Chọn một",
                                                          "audience": "PUBLIC", "poll_options": ["Go", "Rust", "Zig"], "publish": True})
    st, v1 = gw(B, "POST", "publishing", f"/v1/glints/{poll['id']}/vote", {"position": 1})
    st2, v2 = gw(B, "POST", "publishing", f"/v1/glints/{poll['id']}/vote", {"position": 2})
    votes = [o["votes"] for o in v2["poll"]] if v2 else []
    check("one vote per user", st == 200 and st2 == 200 and votes == [0, 1, 0] and v2["my_vote"] == 1, f"{votes}")

    # 11. Edit with If-Match; stale version -> 409.
    st, ed = gw(A, "PATCH", "publishing", f"/v1/glints/{pub['id']}", {"caption": "Đã sửa"}, {"If-Match": str(pub["version"])})
    st2, _ = gw(A, "PATCH", "publishing", f"/v1/glints/{pub['id']}", {"caption": "x"}, {"If-Match": str(pub["version"])})
    check("edit with If-Match, stale version -> 409", st == 200 and ed["caption"] == "Đã sửa" and st2 == 409, f"{st} {st2}")
    st, _ = gw(B, "PATCH", "publishing", f"/v1/glints/{pub['id']}", {"caption": "hack"}, {"If-Match": str(ed["version"])})
    check("B cannot edit A's Glint (404)", st == 404, f"{st}")

    # 12. A block wins over PUBLIC.
    st, _ = gw(C, "POST", "identity", "/me/blocks", {"blocked_user_id": ids["A"]})
    st2, _ = gw(C, "GET", "publishing", f"/v1/glints/{pub['id']}")
    st3, prof = gw(C, "GET", "publishing", f"/v1/users/{ids['A']}/glints")
    check("after C blocks A, A's Glints are hidden from C", st2 == 404 and st3 == 200 and prof["items"] == [], f"{st} {st2} {st3}")
    st, _ = gw(A, "GET", "publishing", f"/v1/glints/{pub['id']}")
    gw(C, "DELETE", "identity", f"/me/blocks/{ids['A']}")

    # 13. Delete: author deletes; B cannot delete A's Glint.
    st, _ = gw(B, "DELETE", "publishing", f"/v1/glints/{me_only['id']}")
    check("B cannot delete A's private Glint (404)", st == 404, f"{st}")
    st, _ = gw(A, "DELETE", "publishing", f"/v1/glints/{me_only['id']}")
    st2, _ = gw(A, "GET", "publishing", f"/v1/glints/{me_only['id']}")
    check("author deletes; it is gone", st == 204 and st2 == 404, f"{st} {st2}")

    b.close()

passed = sum(1 for _, ok in results if ok)
print(f"{passed}/{len(results)} passed")
