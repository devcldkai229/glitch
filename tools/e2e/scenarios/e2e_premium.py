"""Premium entrance + voice-join entrance E2E (GL-ADR-036)."""
import os
import re
import time
import uuid
from pathlib import Path

from playwright.sync_api import sync_playwright

EXE = str(sorted((Path.home() / "AppData/Local/ms-playwright").glob("chromium-*/chrome-win64/chrome.exe"))[-1])
BASE = os.environ.get("BASE", "http://localhost:3000")
PW = os.environ["WS_PASSWORD"]
SLUG = "hoi-deploy-khong-ngu-vinh"
TEXT = "01a1019f-aa40-7fe5-9bfe-fe23a75a6685"
VOICE = "01a21fb1-627d-7ab8-8f63-772a00f1a35b"
OUT = Path("tools/e2e/scenarios/out/premium")
OUT.mkdir(parents=True, exist_ok=True)
results = []


def check(name, ok, extra=""):
    results.append((name, ok))
    print(("PASS " if ok else "FAIL ") + name + (f"  {extra}" if extra else ""), flush=True)


def login(b, email, errors):
    ctx = b.new_context(viewport={"width": 1440, "height": 900})
    pg = ctx.new_page()
    pg.on("pageerror", lambda e: errors.append(f"{email}: {e}"))
    pg.goto(BASE + "/login")
    pg.get_by_role("button", name="Continue with email").click()
    pg.fill("#login-email", email)
    pg.fill("#login-password", PW)
    pg.locator("form").get_by_role("button", name="Sign in", exact=False).last.click()
    pg.wait_for_url(lambda u: "/login" not in u, timeout=30000)
    return pg


def gw(pg, method, svc, path, body=None):
    r = pg.request.fetch(f"{BASE}/api/gw/{svc}{path}", method=method, data=body, headers={"Origin": BASE, "Content-Type": "application/json"})
    try:
        return r.status, r.json()
    except Exception:  # noqa: BLE001
        return r.status, None


SHAKE_PROBE = """() => { window.__shakes = 0; const orig = Element.prototype.animate;
  Element.prototype.animate = function(k, o) { if (this === document.body) window.__shakes++; return orig.call(this, k, o); }; }"""

with sync_playwright() as p:
    b = p.chromium.launch(headless=True, executable_path=EXE)
    errors = []
    a = login(b, "vu.thu.phuong@demo.glitch.test", errors)   # wears Inferno (premium entrance)
    v = login(b, "pham.an@demo.glitch.test", errors)         # viewer

    st, cat = gw(a, "GET", "cosmetics", "/v1/catalog")
    phoenix = next(i for i in cat["items"] if i["slug"] == "phoenix-rise")
    check("catalog: Phoenix Rise is a premium entrance", phoenix["render"].get("cinematic") is True and phoenix["render"].get("shake") == "strong")
    plain = next(i for i in cat["items"] if i["slug"] == "sprouting-arrival")
    check("catalog: other entrances stay plain", not plain["render"].get("cinematic"))

    # A re-applies Inferno so the loadout pins the premium revision.
    gw(a, "POST", "cosmetics", "/v1/me/claims", {"set": "inferno-set"})
    st, lo = gw(a, "GET", "cosmetics", "/v1/me/loadout")
    st, lo = gw(a, "POST", "cosmetics", "/v1/me/loadout/apply-set", {"set": "inferno-set", "expected_version": lo["version"]})
    check("A wears the premium Inferno entrance", st == 200 and lo["slots"]["community.entrance"]["render"].get("cinematic") is True, f"{st}")

    # Viewer B watches the community; shake probe installed.
    v.goto(f"{BASE}/app/communities/{SLUG}/channels/{TEXT}")
    v.wait_for_load_state("networkidle")
    v.add_style_tag(content="nextjs-portal{display:none!important}")
    v.evaluate(SHAKE_PROBE)
    v.wait_for_timeout(2000)

    # Not in the room yet: refused by the server (Media says not connected).
    gw(a, "POST", "media", "/v1/voice/leave", {})
    st, r = gw(a, "POST", "cosmetics", "/v1/effects/voice-join", {"channel_id": VOICE})
    check("voice-join before joining -> not_eligible", st == 200 and r == {"played": False, "reason": "not_eligible"}, f"{st} {r}")

    # A joins the voice room (Media admission), then asks for the entrance.
    st, j = gw(a, "POST", "media", f"/v1/voice/channels/{VOICE}/join", {"idempotency_key": str(uuid.uuid4()), "display_name": "Vũ Thu Phương"})
    check("A admitted to the voice room", st == 200, f"{st} {str(j)[:120]}")
    for k in list(range(1)):
        pass
    t0 = time.time()
    st, r = gw(a, "POST", "cosmetics", "/v1/effects/voice-join", {"channel_id": VOICE})
    if r and r.get("reason") == "cooldown":
        print("note: server cooldown from an earlier run; clear fx:voice keys and rerun")
    check("voice-join plays", st == 200 and r == {"played": True, "reason": "played"}, f"{st} {r}")
    try:
        v.wait_for_selector("text=/joined voice|vừa vào kênh thoại/", timeout=8000)
        check("viewer sees the full-screen voice intro", True, f"{round(time.time() - t0, 2)}s")
        v.wait_for_timeout(1100)
        v.screenshot(path=str(OUT / "voice-join-cinematic.png"))
    except Exception as e:  # noqa: BLE001
        check("viewer sees the full-screen voice intro", False, str(e)[:100])
    line = v.locator("[role=status]").filter(has_text=re.compile("vừa vào kênh thoại|joined voice")).first.inner_text()
    check("intro names the voice channel", "Wave 28048" in line, line.replace("\n", " | "))
    shakes = v.evaluate("() => window.__shakes")
    check("viewer page shook once (strong)", shakes == 1, f"{shakes}")
    st, r = gw(a, "POST", "cosmetics", "/v1/effects/voice-join", {"channel_id": VOICE})
    check("second voice-join -> cooldown", r == {"played": False, "reason": "cooldown"}, f"{r}")
    v.wait_for_timeout(3500)
    gone = v.locator("[role=status]").filter(has_text=re.compile("vừa vào kênh thoại|joined voice")).count()
    check("intro clears itself", gone == 0, f"{gone}")

    # Viewer turns shaking off: the next premium entrance does not shake.
    v.evaluate("() => { const k='glitch.cosmetics.prefs'; const p=JSON.parse(localStorage.getItem(k)||'{}'); p.allowShake=false; localStorage.setItem(k, JSON.stringify(p)); }")
    v.reload()
    v.wait_for_load_state("networkidle")
    v.evaluate(SHAKE_PROBE)
    v.wait_for_timeout(1500)
    # A previews its own premium entrance in Studio (local only) and the viewer gets nothing.
    a.goto(f"{BASE}/app/profile/decorate")
    a.wait_for_load_state("networkidle")
    a.add_style_tag(content="nextjs-portal{display:none!important}")
    a.evaluate(SHAKE_PROBE)
    a.wait_for_timeout(1500)
    a.get_by_role("button", name=re.compile("^(Play entrance|Phát hiệu ứng xuất hiện)$")).first.click()
    try:
        a.wait_for_selector("text=/just arrived|vừa đến/", timeout=5000)
        a.wait_for_timeout(1000)
        a.screenshot(path=str(OUT / "studio-premium-preview.png"))
        check("Studio previews the premium intro locally", True)
    except Exception as e:  # noqa: BLE001
        check("Studio previews the premium intro locally", False, str(e)[:100])
    check("Studio preview shook A's page", a.evaluate("() => window.__shakes") == 1)
    v.wait_for_timeout(1500)
    check("a local preview never reaches others", v.locator("[role=status]").filter(has_text=re.compile("vừa đến|just arrived")).count() == 0)

    # Server rule: shake/cinematic only on LEGENDARY entrance effects (designer API).
    d = login(b, "ly.kim.hanh@demo.glitch.test", errors)
    st, _ = gw(d, "POST", "cosmetics", "/v1/designer/items", {"slot": "avatar.frame", "rarity": "LEGENDARY", "name": {"en": "x", "vi": "x"},
                                                             "render": {"asset": "pvfx/fire/phoenix-burst", "cinematic": True}})
    check("cinematic on an avatar frame -> 400", st == 400, f"{st}")
    st, _ = gw(d, "POST", "cosmetics", "/v1/designer/items", {"slot": "community.entrance", "rarity": "EPIC", "name": {"en": "x", "vi": "x"},
                                                             "render": {"asset": "pvfx/fire/phoenix-burst", "shake": "strong"}})
    check("shake on an epic entrance -> 400", st == 400, f"{st}")

    gw(a, "POST", "media", "/v1/voice/leave", {})
    print("page errors:", errors[:5])
    print(f"{sum(ok for _, ok in results)}/{len(results)} passed")
    b.close()
