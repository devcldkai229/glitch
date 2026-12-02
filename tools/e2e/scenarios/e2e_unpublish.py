"""E2E: a published designer pack is unpublished from the pack composer (it
leaves the Shop), edited, and published again (it is back in the Shop)."""
import os
import re
import uuid

from playwright.sync_api import expect, sync_playwright

exec(open(os.path.join(os.path.dirname(__file__), "e2e_glints.py"), encoding="utf-8").read().split("tmp = Path(")[0])
SHOTS = os.path.join(os.path.dirname(__file__), "glints-ui")
TAG = uuid.uuid4().hex[:5]

with sync_playwright() as p:
    b = p.chromium.launch(headless=True, executable_path=EXE)
    D = login(b, "ly.kim.hanh@demo.glitch.test")
    D.set_viewport_size({"width": 1600, "height": 1000})
    # A throwaway collection + pack built from catalog items, published through the API.
    st, cat = gw(D, "GET", "cosmetics", "/v1/catalog")
    by = {}
    for it in cat["items"]:
        if it.get("origin") != "DESIGNER" and it["status"] == "PUBLISHED":
            by.setdefault(it["slots"][0], it["slug"])
    st, col = gw(D, "POST", "cosmetics", "/v1/designer/collections",
                 {"theme": f"test-{TAG}", "name": {"en": f"Test {TAG}", "vi": f"Thử {TAG}"}, "description": {"en": "", "vi": ""}, "colors": ["#22d3ee"], "expected_version": 0})
    check("test collection", st in (200, 201), (st, col))
    slots = {"avatar.frame": by["avatar.frame"], "community.entrance": by["community.entrance"]}
    st, pack = gw(D, "POST", "cosmetics", f"/v1/designer/collections/{col['slug']}/sets",
                  {"collection": col["slug"], "name": {"en": f"Pack {TAG}", "vi": f"Gói {TAG}"}, "description": {"en": "", "vi": ""}, "slots": slots, "price": None, "expected_version": 0})
    check("test pack", st in (200, 201), (st, pack))
    st, _ = gw(D, "POST", "cosmetics", f"/v1/designer/collections/{col['slug']}/publish", {"expected_version": col["version"]})
    check("published through the API", st == 200, st)

    def in_shop():
        st, c = gw(D, "GET", "cosmetics", "/v1/catalog")
        return any(s["slug"] == pack["slug"] for s in c["sets"])

    check("the pack is in the Shop", in_shop())

    D.goto(BASE + "/app/designer")
    D.get_by_label(re.compile("Open a pack|Mở một gói")).select_option(pack["slug"])
    life = D.locator("[data-testid=pack-lifecycle]")
    expect(life).to_contain_text(re.compile("Published|Đã phát hành", re.I), timeout=15000)
    D.locator("[data-testid=pack-unpublish]").click()
    expect(D.locator("[data-testid=pack-publish]")).to_be_visible(timeout=15000)
    check("Unpublish turns the pack back into a draft", True)
    check("the pack left the Shop", not in_shop())
    D.screenshot(path=os.path.join(SHOTS, "composer-unpublished.png"))

    # Edit the draft (rename) and save, then publish again.
    D.get_by_label(re.compile("^(Name \\(English\\)|Tên \\(tiếng Anh\\))")).first.fill(f"Pack {TAG} v2")
    D.get_by_role("button", name=re.compile("^(Save changes|Lưu thay đổi)$")).click()
    expect(D.get_by_text(re.compile("Saved|Đã lưu")).first).to_be_visible(timeout=20000)
    st, ws = gw(D, "GET", "cosmetics", "/v1/designer/workspace")
    edited = next(s for s in ws["sets"] if s["slug"] == pack["slug"])
    check("the draft was edited", edited["name"]["en"] == f"Pack {TAG} v2" and edited["status"] == "DRAFT", edited["name"])
    D.locator("[data-testid=pack-publish]").click()
    expect(D.locator("[data-testid=pack-unpublish]")).to_be_visible(timeout=15000)
    check("Publish puts it back in the Shop", in_shop())
    D.screenshot(path=os.path.join(SHOTS, "composer-republished.png"))

    b.close()

# Clean up: delete the throwaway collection and pack (catalog items it borrowed stay).
import subprocess
sql = f"""BEGIN;
DELETE FROM cosmetics.decorated_set_slots WHERE set_id IN (SELECT id FROM cosmetics.decorated_sets WHERE slug = '{pack['slug']}');
DELETE FROM cosmetics.decorated_sets WHERE slug = '{pack['slug']}';
DELETE FROM cosmetics.collections WHERE slug = '{col['slug']}' AND origin = 'DESIGNER';
COMMIT;"""
out = subprocess.run(["docker", "exec", "-i", "glitch-postgres", "psql", "-U", "glitch", "-d", "glitch", "-v", "ON_ERROR_STOP=1", "-tA"], input=sql, capture_output=True, text=True)
left = subprocess.run(["docker", "exec", "glitch-postgres", "psql", "-U", "glitch", "-d", "glitch", "-tAc",
                       f"SELECT count(*) FROM cosmetics.collections WHERE slug = '{col['slug']}'"], capture_output=True, text=True).stdout.strip()
check("test data deleted", out.returncode == 0 and left == "0", (out.stderr[-200:], left))

failed = [n for n, ok in results if not ok]
print(f"\n{len(results) - len(failed)}/{len(results)} passed")
if failed:
    print("failed:", failed)
