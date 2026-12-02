"""Visual check: the shop sells the 12 new packs (no old ones), a pack opens
in its dialog, and Glint Flow keeps its controls in a left column."""
import os

from playwright.sync_api import expect, sync_playwright

exec(open(os.path.join(os.path.dirname(__file__), "e2e_glints.py"), encoding="utf-8").read().split("tmp = Path(")[0])
SHOTS = os.path.join(os.path.dirname(__file__), "glints-ui")
os.makedirs(SHOTS, exist_ok=True)
NEW = ["Phoenix Ascendant|Phượng hoàng tái sinh", "Storm Sovereign|Chúa tể bão tố", "Frostbound Throne|Ngai băng vĩnh cửu",
       "Celestial Choir|Thánh ca thiên giới", "Arcane Sanctum|Thánh điện bí thuật", "Void Walker|Kẻ du hành hư không",
       "Enchanted Grove|Khu rừng mê hoặc", "Neon Grid|Lưới Neon", "Sweetheart|Người thương", "Golden Hoard|Kho báu hoàng kim",
       "Rainy Lantern Night|Đêm mưa đèn lồng", "Firework Gala|Dạ hội pháo hoa"]
OLD = ["Mystic Forest", "Rừng huyền bí", "Cyber Glitch", "Inferno", "Rồng Lửa", "Stormcaller", "Cozy Friends"]

with sync_playwright() as p:
    b = p.chromium.launch(headless=True, executable_path=EXE)
    a = login(b, "ly.kim.hanh@demo.glitch.test")
    a.set_viewport_size({"width": 1600, "height": 1000})
    a.goto(BASE + "/app/shop")
    cards = a.locator("[data-testid=pack-card]")
    expect(cards.first).to_be_visible(timeout=30000)
    a.wait_for_timeout(2500)
    text = " ".join(cards.all_inner_texts())
    check("12 packs on sale", cards.count() == 12, cards.count())
    check("every new pack listed", all(any(n in text for n in pair.split("|")) for pair in NEW))
    check("no old pack listed", not any(o in text for o in OLD), [o for o in OLD if o in text])
    a.screenshot(path=os.path.join(SHOTS, "shop-packs-new.png"), full_page=True)
    cards.first.click()
    dlg = a.locator("[data-testid=pack-dialog]")
    expect(dlg).to_be_visible(timeout=10000)
    a.wait_for_timeout(2500)
    a.screenshot(path=os.path.join(SHOTS, "shop-pack-dialog.png"))
    check("pack dialog opens", True)
    a.keyboard.press("Escape")

    a.goto(BASE + "/app/glints")
    head = a.locator("header", has=a.get_by_role("heading", name="Glint Flow"))
    expect(head).to_be_visible(timeout=20000)
    box = head.bounding_box()
    check("Glint Flow controls sit in a left column", box["height"] > 300 and box["width"] < 260, box)
    a.wait_for_timeout(1500)
    a.screenshot(path=os.path.join(SHOTS, "glint-flow-column.png"))
    a.set_viewport_size({"width": 420, "height": 860})
    a.wait_for_timeout(800)
    box = head.bounding_box()
    check("narrow screens keep a top bar", box["height"] < 140, box)
    a.screenshot(path=os.path.join(SHOTS, "glint-flow-narrow.png"))
    b.close()

failed = [n for n, ok in results if not ok]
print(f"\n{len(results) - len(failed)}/{len(results)} passed")
if failed:
    print("failed:", failed)
