"""E2E: in the pack composer, the selected animation shows a transform box;
corners resize it, the round handle rotates it (main animation and scene layer)."""
import os
import re

from playwright.sync_api import expect, sync_playwright

exec(open(os.path.join(os.path.dirname(__file__), "e2e_glints.py"), encoding="utf-8").read().split("tmp = Path(")[0])
SHOTS = os.path.join(os.path.dirname(__file__), "glints-ui")


def drag(pg, loc, dx, dy):
    b = loc.bounding_box()
    x, y = b["x"] + b["width"] / 2, b["y"] + b["height"] / 2
    pg.mouse.move(x, y)
    pg.mouse.down()
    for i in range(1, 11):
        pg.mouse.move(x + dx * i / 10, y + dy * i / 10)
    pg.mouse.up()


def slider_text(pg, label):
    row = pg.locator("label, div").filter(has_text=re.compile("^" + label)).last
    return row.inner_text()


with sync_playwright() as p:
    b = p.chromium.launch(headless=True, executable_path=EXE)
    D = login(b, "ly.kim.hanh@demo.glitch.test")
    D.set_viewport_size({"width": 1600, "height": 1000})
    D.goto(BASE + "/app/designer")
    D.get_by_role("button", name=re.compile("^(New pack|Gói mới)$")).first.click()
    D.get_by_role("radio", name=re.compile("GLITCH")).first.click() if D.get_by_role("radio", name=re.compile("GLITCH")).count() else None
    D.get_by_text(re.compile("^(Built into GLITCH|Có sẵn của GLITCH)$")).first.click()
    tile = D.locator("button[aria-pressed]").filter(has=D.locator("canvas, img, span")).first
    tile.wait_for(timeout=30000)
    tile.click()
    card = D.get_by_text(re.compile("Đây là cách|This is how")).first
    cb = card.bounding_box()
    D.mouse.click(cb["x"] + cb["width"] / 2, cb["y"] - 40)
    gizmo = D.locator("[data-testid=gizmo]")
    expect(gizmo).to_be_visible(timeout=10000)
    check("the selected animation shows a transform box", True)
    before = gizmo.bounding_box()
    drag(D, D.locator("[data-gizmo=scale][data-corner=se]"), 60, 60)
    D.wait_for_timeout(400)
    after = gizmo.bounding_box()
    check("dragging a corner enlarges it", after["width"] > before["width"] + 20, (round(before["width"]), round(after["width"])))
    drag(D, D.locator("[data-gizmo=rotate]"), 120, 40)
    D.wait_for_timeout(400)
    t = gizmo.get_attribute("style") or ""
    m = re.search(r"rotate\((-?[\d.]+)deg\)", t)
    check("dragging the round handle rotates it", m is not None and abs(float(m.group(1))) > 10, m and m.group(1))
    rot = D.get_by_text(re.compile(r"^-?\d+°$")).first.inner_text()
    check("the rotation shows in the layer panel", rot != "0°", rot)
    D.screenshot(path=os.path.join(SHOTS, "composer-gizmo.png"))
    b.close()

failed = [n for n, ok in results if not ok]
print(f"\n{len(results) - len(failed)}/{len(results)} passed")
if failed:
    print("failed:", failed)
