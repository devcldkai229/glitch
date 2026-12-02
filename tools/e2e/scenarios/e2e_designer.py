"""Designer Studio E2E (GL-ADR-035): designer imports, builds, prices, publishes; a buyer sees it."""
import os
import re
import time
from pathlib import Path

from playwright.sync_api import sync_playwright

EXE = str(sorted((Path.home() / "AppData/Local/ms-playwright").glob("chromium-*/chrome-win64/chrome.exe"))[-1])
BASE = os.environ.get("BASE", "http://localhost:3000")
PW = os.environ["WS_PASSWORD"]
PACK_DIR = "tools/pvfx-foundry-thirteen-spritesheets/effects/holy"
OUT = Path("tools/e2e/scenarios/out/designer")
OUT.mkdir(parents=True, exist_ok=True)
STAMP = time.strftime("%H%M%S")
results = []


def check(name, ok, extra=""):
    results.append((name, ok))
    print(("PASS " if ok else "FAIL ") + name + (f"  {extra}" if extra else ""), flush=True)


def login(b, email, errors):
    ctx = b.new_context(viewport={"width": 1600, "height": 1000})
    pg = ctx.new_page()
    pg.on("pageerror", lambda e: errors.append(f"{email}: {e}"))
    pg.goto(BASE + "/login")
    pg.get_by_role("button", name="Continue with email").click()
    pg.fill("#login-email", email)
    pg.fill("#login-password", PW)
    pg.locator("form").get_by_role("button", name="Sign in", exact=False).last.click()
    pg.wait_for_url(lambda u: "/login" not in u, timeout=30000)
    return pg


def gw(pg, method, path, body=None):
    r = pg.request.fetch(BASE + "/api/gw/cosmetics/v1" + path, method=method, data=body,
                         headers={"Origin": BASE, "Content-Type": "application/json"})
    try:
        return r.status, r.json()
    except Exception:  # noqa: BLE001
        return r.status, None


def css(pg):
    pg.add_style_tag(content="nextjs-portal{display:none!important}")


def tab(pg, en, vi):
    pg.get_by_role("tab", name=re.compile(f"{en}|{vi}")).click()
    pg.wait_for_timeout(800)


with sync_playwright() as p:
    b = p.chromium.launch(headless=True, executable_path=EXE)
    errors = []
    d = login(b, "ly.kim.hanh@demo.glitch.test", errors)
    buyer = login(b, "pham.an@demo.glitch.test", errors)

    st, me = gw(d, "GET", "/designer/me")
    check("designer role resolved", st == 200 and me == {"designer": True}, f"{st} {me}")
    st, me = gw(buyer, "GET", "/designer/me")
    check("regular user is not a designer", st == 200 and me == {"designer": False})
    st, _ = gw(buyer, "GET", "/designer/workspace")
    check("regular user: workspace -> 403", st == 403, f"got {st}")
    st, _ = gw(buyer, "POST", "/designer/collections", {"theme": "x", "name": {"en": "x", "vi": "x"}, "colors": ["#ffffff"]})
    check("regular user: create collection -> 403", st == 403, f"got {st}")

    # --- Library: import a PVFX family folder through the UI.
    d.goto(BASE + "/app/designer")
    d.wait_for_load_state("networkidle")
    css(d)
    tab(d, "Asset library", "Thư viện asset")
    d.locator("input[webkitdirectory]").set_input_files(PACK_DIR)
    d.wait_for_timeout(1500)
    found = d.get_by_text(re.compile(r"(\d+) sheets found|Tìm thấy (\d+) sheet")).inner_text()
    n = int(re.search(r"\d+", found).group())
    check("folder parsed (lit/grid only)", n == 14, found)
    d.get_by_role("button", name=re.compile(r"Import \d+ sheets|Nhập \d+ sheet")).click()
    t0 = time.time()
    d.wait_for_function("() => /(\\d+)\\/(\\d+)/.test(document.body.innerText) && (()=>{const m=document.body.innerText.match(/(\\d+)\\/(\\d+) (done|)|Xong (\\d+)\\/(\\d+)/);return m && (m[1]||m[4])===(m[2]||m[5])})()", timeout=180000)
    progress = d.get_by_text(re.compile(r"done ·|Xong \d+")).inner_text()
    check("14 sheets imported (new or already in the library), none failed", re.search(r"· 0 failed|· 0 lỗi", progress) is not None, f"{progress} in {round(time.time()-t0,1)}s")
    try:
        d.wait_for_function("() => document.querySelectorAll('main ul li canvas').length >= 14", timeout=20000)
    except Exception:  # noqa: BLE001
        pass
    tiles = d.locator("main ul li canvas").count()
    check("library grid draws uploaded sheets", tiles >= 14, f"{tiles} canvases")
    d.screenshot(path=str(OUT / "library.png"))

    # Re-import is idempotent (content hash).
    st, lib = gw(d, "GET", "/designer/assets?q=halo&limit=10")
    halo = next((a for a in (lib or {}).get("items", []) if "Halo" in a["name"]), None)
    check("library search finds Halo Crown", st == 200 and halo is not None, str([a["name"] for a in (lib or {}).get("items", [])]))

    # --- Effects: make an avatar frame from the uploaded halo, drag it, save.
    tab(d, "Single effects", "Hiệu ứng lẻ")
    d.get_by_role("button", name=re.compile(r"Choose an asset to start|Chọn một asset để bắt đầu")).click()
    d.get_by_role("dialog").get_by_placeholder(re.compile("Search assets|Tìm asset")).fill("halo")
    d.wait_for_timeout(1200)
    d.get_by_role("dialog").locator("button[aria-pressed]").first.click()
    d.wait_for_timeout(800)
    d.fill("#fx-en", f"Holy Halo {STAMP}")
    d.fill("#fx-vi", f"Hào quang thánh {STAMP}")
    stage = d.locator("[role=application]").first
    box = stage.bounding_box()
    d.mouse.move(box["x"] + box["width"] / 2, box["y"] + box["height"] / 2)
    d.mouse.down()
    d.mouse.move(box["x"] + box["width"] / 2, box["y"] + box["height"] / 2 - 40, steps=6)
    d.mouse.up()
    d.wait_for_timeout(400)
    vert = d.locator("input[type=range]").nth(1).input_value()
    check("dragging the preview moves the effect", float(vert) < 0, f"vertical offset {vert}")
    d.screenshot(path=str(OUT / "effect-editor.png"))
    d.get_by_role("button", name=re.compile(r"^(Create effect|Tạo hiệu ứng)$")).click()
    d.wait_for_timeout(1500)

    # Second effect via API (nameplate from a bundled sheet) and a profile effect from an upload.
    st, ws = gw(d, "GET", "/designer/workspace")
    frame = next((i for i in ws["items"] if i["name"]["en"] == f"Holy Halo {STAMP}"), None)
    check("effect saved as draft with offset", frame is not None and frame["status"] == "DRAFT" and frame["render"].get("offset", [0, 0])[1] < 0,
          str(frame and frame["render"]))
    st, plate = gw(d, "POST", "/designer/items", {"slot": "nameplate.base", "rarity": "EPIC", "name": {"en": f"Dawn plate {STAMP}", "vi": f"Bảng bình minh {STAMP}"},
                                                  "render": {"asset": "pvfx/holy/halo-crown", "colors": ["#fde68a", "#f59e0b"]}})
    check("nameplate effect via API", st == 200, f"{st} {plate}")
    st, enter = gw(d, "POST", "/designer/items", {"slot": "community.entrance", "rarity": "LEGENDARY", "name": {"en": f"Dawn arrival {STAMP}", "vi": f"Bình minh xuất hiện {STAMP}"},
                                                  "render": {"asset": "pvfx/holy/holy-nova", "colors": ["#fde68a", "#f59e0b"], "shake": "soft", "cinematic": True}})
    check("premium entrance effect via API", st == 200 and enter["render"].get("cinematic") is True, f"{st}")
    st, bad = gw(d, "POST", "/designer/items", {"slot": "avatar.aura", "rarity": "EPIC", "name": {"en": "x", "vi": "x"}, "render": {"asset": "https://evil.example/x.png"}})
    check("render spec outside the whitelist -> 400", st == 400, f"{st}")

    # --- Collections: create, pack with price, publish.
    tab(d, "Collections", "Bộ sưu tập")
    d.get_by_role("button", name=re.compile(r"New collection|Bộ sưu tập mới")).first.click()
    d.wait_for_timeout(500)
    d.fill("#col-en", f"Dawn Chorus {STAMP}")
    d.fill("#col-vi", f"Khúc ca bình minh {STAMP}")
    d.fill("#col-den", "Golden light for early risers")
    d.get_by_role("button", name=re.compile(r"^(Create collection|Tạo bộ sưu tập)$")).click()
    d.wait_for_timeout(1500)
    d.get_by_role("button", name=re.compile(r"^(New pack|Gói mới)$")).click()
    d.fill("#pk-en", f"Dawn pack {STAMP}")
    d.fill("#pk-vi", f"Gói bình minh {STAMP}")
    d.select_option("#pk-avatar\\.frame", frame["slug"])
    d.select_option("#pk-nameplate\\.base", plate["slug"])
    d.select_option("#pk-community\\.entrance", enter["slug"])
    d.fill("#pk-amount", "4.99")
    d.wait_for_timeout(800)
    d.screenshot(path=str(OUT / "pack-editor.png"))
    d.get_by_role("button", name=re.compile(r"^(Create pack|Tạo gói)$")).click()
    d.wait_for_timeout(1500)
    st, ws = gw(d, "GET", "/designer/workspace")
    col = next(c for c in ws["collections"] if c["name"]["en"] == f"Dawn Chorus {STAMP}")
    pack = next(s for s in ws["sets"] if s["collection"] == col["slug"])
    check("pack saved with price 499 USD", pack["price"] == {"amount_minor": 499, "currency": "USD"}, str(pack["price"]))
    d.get_by_role("button", name=re.compile(r"^(Publish to Shop|Phát hành lên Shop)$")).first.click()
    d.get_by_role("dialog").get_by_role("button", name=re.compile(r"^(Publish to Shop|Phát hành lên Shop)$")).click()
    d.wait_for_timeout(2000)
    st, ws = gw(d, "GET", "/designer/workspace")
    col = next(c for c in ws["collections"] if c["slug"] == col["slug"])
    check("collection published", col["status"] == "PUBLISHED", col["status"])
    d.screenshot(path=str(OUT / "collection-published.png"))

    # --- Buyer: sees it in the Shop with the price, cannot claim it, uploaded art loads.
    st, cat = gw(buyer, "GET", "/catalog")
    listed = next((s for s in cat["sets"] if s["slug"] == pack["slug"]), None)
    check("buyer catalog lists the priced pack", listed is not None and listed["acquire"]["type"] == "PRICE" and listed["price"]["amount_minor"] == 499)
    st, body = gw(buyer, "POST", "/me/claims", {"set": pack["slug"]})
    check("priced pack cannot be claimed -> 409 NOT_FOR_SALE", st == 409 and body.get("error") == "NOT_FOR_SALE", f"{st} {body}")
    st, body = gw(buyer, "POST", "/me/claims", {"items": [frame["slug"]]})
    check("designer single item cannot be claimed", st == 409, f"{st}")
    asset_id = frame["render"]["asset"].split("/")[1]
    r = buyer.request.get(f"{BASE}/api/cosmetics/assets/{asset_id}/sheet.png")
    check("buyer loads the published uploaded sheet", r.status == 200 and r.headers.get("content-type") == "image/png", f"{r.status}")
    st, full = gw(d, "GET", "/designer/assets?limit=100")
    used = {i["render"]["asset"].split("/")[1] for i in ws["items"] if i["render"]["asset"].startswith("asset/") and i["status"] != "DRAFT"}
    other = next(a for a in full["items"] if a["id"] not in used)
    r = buyer.request.get(f"{BASE}/api/cosmetics/assets/{other['id']}/sheet.png")
    check("buyer cannot load an unpublished upload -> 404", r.status == 404, f"{r.status}")

    buyer.goto(BASE + "/app/shop")
    buyer.wait_for_load_state("networkidle")
    css(buyer)
    buyer.wait_for_timeout(2000)
    sec = buyer.locator("section", has_text=re.compile(f"(Dawn Chorus|Khúc ca bình minh) {STAMP}")).first
    sec.scroll_into_view_if_needed()
    buyer.wait_for_timeout(1500)
    txt = sec.inner_text()
    check("shop shows the collection with $4.99 and coming soon", re.search(r"\$4[.,]99|4,99", txt) is not None and re.search("coming soon|sắp mở bán", txt, re.I) is not None, txt[:160].replace("\n", " | "))
    sec.screenshot(path=str(OUT / "shop-designer-collection.png"))

    buyer.goto(BASE + "/app/designer")
    buyer.wait_for_load_state("networkidle")
    locked = buyer.get_by_text(re.compile("Designer Studio is for GLITCH designers|Designer Studio dành cho designer")).count()
    check("non-designer sees the locked page", locked == 1)
    rail = d.get_by_role("link", name=re.compile("Designer Studio")).count()
    check("designer sees the nav entry", rail >= 1, f"{rail}")

    print("page errors:", errors[:5])
    print(f"{sum(ok for _, ok in results)}/{len(results)} passed")
    b.close()
