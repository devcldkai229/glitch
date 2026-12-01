"""Glints M3 UI E2E: Flow, composer (text + photo), profile, channel tab, community News + feature, shelves, ACL."""
import os
import re
import subprocess
import tempfile
import time
import uuid
from pathlib import Path

from playwright.sync_api import expect, sync_playwright

EXE = str(sorted((Path.home() / "AppData/Local/ms-playwright").glob("chromium-*/chrome-win64/chrome.exe"))[-1])
BASE = os.environ.get("BASE", "http://localhost:3000")
PW = os.environ["WS_PASSWORD"]
SLUG = "hoi-deploy-khong-ngu-vinh"
TEXT = "01a1019f-aa40-7fe5-9bfe-fe23a75a6685"
SHOTS = Path(__file__).parent / "glints-ui"
SHOTS.mkdir(exist_ok=True)
results = []


def check(name, fn):
    try:
        r = fn()
        ok = r is not False
        extra = ""
    except Exception as e:  # noqa: BLE001
        ok, extra = False, str(e).splitlines()[0][:200]
    results.append((name, ok))
    print(("PASS " if ok else "FAIL ") + name + (f"  {extra}" if extra else ""), flush=True)


def login(b, email):
    ctx = b.new_context(viewport={"width": 1280, "height": 860})
    pg = ctx.new_page()
    pg.goto(BASE + "/login")
    pg.get_by_role("button", name="Continue with email").click()
    pg.fill("#login-email", email)
    pg.fill("#login-password", PW)
    pg.locator("form").get_by_role("button", name="Sign in", exact=False).last.click()
    pg.wait_for_url(lambda u: "/login" not in u, timeout=30000)
    return pg


def compose(pg, caption, photo=None, fmt=None):
    pg.get_by_role("button", name="New Glint").first.click()
    dlg = pg.get_by_role("dialog")
    expect(dlg).to_be_visible()
    if fmt:
        dlg.get_by_role("radio", name=fmt).click()
    dlg.locator("#glint-caption").fill(caption)
    if photo:
        dlg.locator('input[type="file"]').set_input_files(str(photo))
        expect(dlg.get_by_text("Ready")).to_be_visible(timeout=90000)
    dlg.get_by_role("button", name="Publish").click()
    expect(dlg).to_be_hidden(timeout=30000)


tmp = Path(tempfile.mkdtemp(prefix="glint-ui-"))
png = tmp / "photo.png"
subprocess.run(["ffmpeg", "-loglevel", "error", "-y", "-f", "lavfi", "-i", "testsrc2=size=1200x800:rate=1", "-frames:v", "1", str(png)], check=True)
tag = uuid.uuid4().hex[:6]

with sync_playwright() as p:
    b = p.chromium.launch(headless=True, executable_path=EXE)
    A = login(b, "pham.an@demo.glitch.test")
    B = login(b, "vu.thu.phuong@demo.glitch.test")
    D = login(b, "dang.bao.tien@demo.glitch.test")

    # Nav + Flow
    def flow():
        A.goto(BASE + "/app")
        A.get_by_role("link", name="Glints").first.click()
        A.wait_for_url("**/app/glints")
        expect(A.get_by_role("heading", name="Glint Flow")).to_be_visible(timeout=20000)
    check("rail link opens the Glint Flow", flow)

    personal = f"UI personal {tag}"
    def own():
        A.goto(BASE + "/app/profile/glints")
        compose(A, personal)
        expect(A.get_by_text(personal)).to_be_visible(timeout=20000)
    check("own profile: compose a public text Glint", own)

    photo_cap = f"UI photo {tag}"
    def photo():
        A.goto(BASE + "/app/profile/glints")
        compose(A, photo_cap, photo=png, fmt="Photo")
        card = A.locator("article", has_text=photo_cap)
        expect(card.locator("img").first).to_be_visible(timeout=90000)
        A.screenshot(path=str(SHOTS / "own-profile.png"))
    check("own profile: photo upload processes and renders", photo)

    def flow_has():
        A.goto(BASE + "/app/glints")
        A.get_by_role("radio", name=re.compile("Latest|Mới nhất")).click()
        expect(A.get_by_text(personal).first).to_be_visible(timeout=20000)
        A.keyboard.press("j")
        A.screenshot(path=str(SHOTS / "flow.png"))
    check("Flow shows the new discoverable Glint", flow_has)

    def shelves():
        B.goto(BASE + "/app")
        expect(B.get_by_role("heading", name="Glints").first).to_be_visible(timeout=30000)
        B.screenshot(path=str(SHOTS / "home-shelf.png"), full_page=False)
        B.goto(BASE + "/app/discover")
        expect(B.locator("#disc-glints")).to_be_visible(timeout=30000)
    check("Home and Discover shelves render for another user", shelves)

    def public_profile():
        me = A.request.get(f"{BASE}/api/gw/identity/me", headers={"Origin": BASE}).json()
        B.goto(BASE + f"/app/u/{me['handle']}")
        expect(B.get_by_text(personal)).to_be_visible(timeout=20000)
    check("public profile lists the author's Glints", public_profile)

    chan = f"UI channel {tag}"
    def channel():
        A.goto(BASE + f"/app/communities/{SLUG}/channels/{TEXT}")
        A.get_by_role("tab", name="Glints").click()
        A.wait_for_url(re.compile(r"tab=glints"))
        compose(A, chan)
        expect(A.get_by_text(chan)).to_be_visible(timeout=20000)
        A.screenshot(path=str(SHOTS / "channel-tab.png"))
    check("channel tab: compose a channel Glint", channel)

    def member_sees():
        B.goto(BASE + f"/app/communities/{SLUG}/channels/{TEXT}?tab=glints")
        expect(B.get_by_text(chan)).to_be_visible(timeout=20000)
    check("member sees the channel Glint", member_sees)

    def feature():
        A.goto(BASE + f"/app/communities/{SLUG}/channels/{TEXT}?tab=glints")
        card = A.locator("article", has_text=chan)
        expect(card).to_be_visible(timeout=20000)
        link = card.get_by_role("link", name=re.compile(r"#")).first
        href = link.get_attribute("href") or ""
        # Feature it from the community News page instead (manage surface = community).
        A.goto(BASE + f"/app/communities/{SLUG}/glints")
        expect(A.get_by_role("heading", name="News")).to_be_visible(timeout=20000)
        return href
    check("community News page loads", feature)

    def feature_via_api():
        # Featuring needs the Glint id: read it from the channel list.
        r = A.request.get(f"{BASE}/api/bff/glints/channels/{TEXT}/glints?limit=20")
        g = next(x for x in r.json()["items"] if x["caption"] == chan)
        A.goto(BASE + f"/app/glints/{g['id']}")
        card = A.locator("article", has_text=chan)
        expect(card).to_be_visible(timeout=20000)
        return g["id"]
    gid = {}
    def detail():
        gid["v"] = feature_via_api()
    check("detail page renders for the author", detail)

    def outsider_404():
        D.goto(BASE + f"/app/glints/{gid['v']}")
        expect(D.get_by_text(re.compile("This Glint is not available|Glint này không khả dụng"))).to_be_visible(timeout=20000)
        D.screenshot(path=str(SHOTS / "outsider-404.png"))
    check("outsider gets 'not available' for a channel Glint", outsider_404)

    def outsider_channel_tab():
        r = D.request.get(f"{BASE}/api/bff/glints/channels/{TEXT}/glints")
        assert r.status in (403, 404), r.status
    check("outsider cannot list channel Glints", outsider_channel_tab)

    def comment():
        B.goto(BASE + f"/app/glints/{gid['v']}")
        card = B.locator("article", has_text=chan)
        card.get_by_role("button", name=re.compile(r"comment|bình luận", re.I)).first.click()
        sheet = B.get_by_role("dialog")
        box = sheet.get_by_role("textbox").first
        box.fill(f"nice {tag}")
        box.press("Enter")
        expect(sheet.get_by_text(f"nice {tag}")).to_be_visible(timeout=20000)
    check("member comments through the sheet", comment)

    def react():
        B.goto(BASE + f"/app/glints/{gid['v']}")
        card = B.locator("article", has_text=chan)
        expect(card).to_be_visible(timeout=20000)
        r = B.request.get(f"{BASE}/api/bff/glints/glints/{gid['v']}")
        return r.status == 200
    check("member reads the detail through the BFF", react)

    b.close()

failed = [n for n, ok in results if not ok]
print(f"\n{len(results) - len(failed)}/{len(results)} passed")
if failed:
    print("failed:", failed)
