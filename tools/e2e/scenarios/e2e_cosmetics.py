"""Two-account E2E for profile cosmetics (GL-ADR-034)."""
import os
import time
from pathlib import Path

from playwright.sync_api import sync_playwright

EXE = str(sorted((Path.home() / "AppData/Local/ms-playwright").glob("chromium-*/chrome-win64/chrome.exe"))[-1])
BASE = os.environ.get("BASE", "http://localhost:3000")
CH = BASE + "/app/communities/hoi-deploy-khong-ngu-vinh/channels/01a1019f-aa40-7fe5-9bfe-fe23a75a6685"
OUT = Path(os.environ.get("OUT_DIR", "tools/e2e/scenarios/out/cosmetics"))
OUT.mkdir(parents=True, exist_ok=True)
PW = os.environ["WS_PASSWORD"]
results = []


def check(name, ok, extra=""):
    results.append((name, ok))
    print(("PASS " if ok else "FAIL ") + name + (f"  {extra}" if extra else ""))


def login(b, email, errors, w=1440, h=900):
    ctx = b.new_context(viewport={"width": w, "height": h})
    pg = ctx.new_page()
    pg.on("console", lambda m: m.type == "error" and errors.append(f"{email}: {m.text[:200]}"))
    pg.on("pageerror", lambda e: errors.append(f"{email}: pageerror {e}"))
    pg.goto(BASE + "/login")
    pg.get_by_role("button", name="Continue with email").click()
    pg.fill("#login-email", email)
    pg.fill("#login-password", PW)
    pg.locator("form").get_by_role("button", name="Sign in", exact=False).last.click()
    pg.wait_for_url(lambda u: "/login" not in u, timeout=30000)
    return pg


def api(pg, method, path, body=None):
    r = pg.request.fetch(BASE + "/api/gw/cosmetics/v1" + path, method=method, data=body,
                         headers={"Origin": BASE, "Content-Type": "application/json"})
    return r.status, (r.json() if r.headers.get("content-type", "").startswith("application/json") else None)


def hide_overlay(pg):
    pg.add_style_tag(content="nextjs-portal{display:none!important;pointer-events:none!important}")


with sync_playwright() as p:
    b = p.chromium.launch(headless=True, executable_path=EXE)
    errors = []
    a = login(b, "pham.an@demo.glitch.test", errors)
    bb = login(b, "vu.thu.phuong@demo.glitch.test", errors)

    st, cat = api(a, "GET", "/catalog")
    base = lambda xs: [x for x in xs if x.get("origin", "CATALOG") == "CATALOG"]
    check("launch catalog 9 collections / 63 items / 9 sets", st == 200 and len(base(cat["collections"])) == 9 and len(base(cat["items"])) == 63 and len(base(cat["sets"])) == 9,
          f"+ designer: {len(cat['collections']) - len(base(cat['collections']))} collections")

    # B wears Inferno through the API (claim + apply).
    st, _ = api(bb, "POST", "/me/claims", {"set": "inferno-set"})
    st2, lb = api(bb, "GET", "/me/loadout")
    st3, lb = api(bb, "POST", "/me/loadout/apply-set", {"set": "inferno-set", "expected_version": lb["version"]})
    check("B claims and applies Inferno", st == 200 and st3 == 200 and len(lb["slots"]) == 7, f"status {st}/{st2}/{st3}")
    st, _ = api(bb, "POST", "/me/loadout/apply-set", {"set": "inferno-set", "expected_version": 0})
    check("stale expected_version -> 409", st == 409, f"got {st}")
    st, body = api(bb, "PUT", "/me/loadout", {"expected_version": lb["version"], "slots": {"avatar.aura": "golden-halo"}})
    check("equip an item not owned -> 409 NOT_OWNED", st == 409 and body.get("error") == "NOT_OWNED", f"got {st} {body}")
    st, body = api(bb, "PUT", "/me/loadout", {"expected_version": lb["version"], "slots": {"avatar.aura": "phoenix-rise"}})
    check("item in the wrong slot -> 400", st == 400, f"got {st}")

    # A uses the shop UI: wear the featured set.
    a.goto(BASE + "/app/shop")
    a.wait_for_load_state("networkidle")
    hide_overlay(a)
    a.wait_for_timeout(2500)
    a.screenshot(path=str(OUT / "shop-1440.png"), full_page=False)
    a.get_by_role("button", name="Wear the whole set").first.click()
    a.wait_for_timeout(2500)
    st, la = api(a, "GET", "/me/loadout")
    check("A wears the featured set from the shop", st == 200 and len(la["slots"]) == 7, f"{len(la.get('slots', {}))} slots")

    a.goto(BASE + "/app/profile/decorate")
    a.wait_for_load_state("networkidle")
    hide_overlay(a)
    a.wait_for_timeout(3000)
    a.screenshot(path=str(OUT / "studio-1440.png"))
    canvases = a.evaluate("() => document.querySelectorAll('aside canvas').length")
    check("studio preview draws sprites", canvases >= 4, f"{canvases} canvases")

    # Public projection for both users.
    st, batch = api(a, "POST", "/loadouts/batch", {"user_ids": [la["user_id"], lb["user_id"]]})
    check("batch loadouts returns both users", st == 200 and len(batch["items"]) == 2)

    # B watches the channel; A opens it -> entrance effect for B.
    bb.goto(CH)
    bb.wait_for_load_state("networkidle")
    hide_overlay(bb)
    bb.wait_for_timeout(2500)
    t0 = time.time()
    a.goto(CH)
    a.wait_for_load_state("networkidle")
    hide_overlay(a)
    try:
        bb.wait_for_selector("text=just arrived", timeout=12000)
        check("B sees A's entrance effect (realtime)", True, f"{round(time.time() - t0, 2)}s after A opened the page")
        bb.wait_for_timeout(700)
        bb.screenshot(path=str(OUT / "entrance-seen-by-b.png"))
    except Exception as e:  # noqa: BLE001
        check("B sees A's entrance effect (realtime)", False, str(e)[:120])

    # A sends a message -> first-message effect on B's screen.
    a.wait_for_timeout(1500)
    box = a.get_by_role("textbox").last
    box.click()
    box.fill("Chào mọi người! (cosmetics E2E)")
    t0 = time.time()
    box.press("Enter")
    try:
        bb.wait_for_function("() => [...document.querySelectorAll('body > span.fixed canvas')].length > 0", timeout=12000)
        check("B sees A's first-message effect on the message", True, f"{round(time.time() - t0, 2)}s after send")
        bb.screenshot(path=str(OUT / "first-message-seen-by-b.png"))
    except Exception as e:  # noqa: BLE001
        check("B sees A's first-message effect on the message", False, str(e)[:120])
    # A second message in the same channel must not play again.
    a.wait_for_timeout(2500)
    box.fill("Tin thứ hai")
    box.press("Enter")
    a.wait_for_timeout(3000)
    again = bb.evaluate("() => [...document.querySelectorAll('body > span.fixed canvas')].length")
    check("second message does not replay the effect", again == 0, f"{again} overlays")

    # Decorations around avatars in chat and member list on B's page.
    bb.get_by_role("button", name="Thành viên").or_(bb.get_by_role("button", name="Members")).first.click()
    bb.wait_for_timeout(2000)
    deco = bb.evaluate("() => document.querySelectorAll('article[id^=msg-] canvas').length")
    plates = bb.evaluate("() => document.querySelectorAll('aside canvas, [class*=isolate] canvas').length")
    check("decorations render in chat and member list", deco > 0 and plates > 0, f"chat {deco}, other {plates}")
    bb.screenshot(path=str(OUT / "workspace-b.png"))

    print("console errors:", len(errors))
    for e in errors[:8]:
        print("  ", e)
    print(f"{sum(ok for _, ok in results)}/{len(results)} passed")
    b.close()
