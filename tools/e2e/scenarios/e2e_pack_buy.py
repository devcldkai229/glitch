"""E2E cosmetic pack bought with Coins (GL-ADR-057) on the real stack.

A designer publishes a pack priced 49,000 đ (129 Coins). The buyer sees the
Coin price in the Shop, buys it from the pack dialog (balance before and
after shown), the saga completes: Coins debited once, every item in the
inventory, the pack worn. Buying again is refused (already owned); after the
designer retires the collection a new order is refused (not for sale).
Test data: the buyer's look is put back, the collection is retired (it
leaves the Shop); the purchase stays in the ledger (append-only).

  uv run --no-project --with playwright python tools/e2e/scenarios/e2e_pack_buy.py
"""
import os
import re
import uuid

from playwright.sync_api import expect, sync_playwright

exec(open(os.path.join(os.path.dirname(__file__), "e2e_live_phase1.py"), encoding="utf-8").read().split("with sync_playwright() as p:")[0])
SHOTS = os.path.join(os.path.dirname(__file__), "out", "pack-buy")
os.makedirs(SHOTS, exist_ok=True)


def cos(pg, method, path, body=None):
    return gw(pg, method, "cosmetics", path, body)


with sync_playwright() as p:
    b = p.chromium.launch(headless=True, executable_path=EXE)
    D = login(b, "ly.kim.hanh@demo.glitch.test")
    U = login(b, "pham.an@demo.glitch.test")
    U.set_viewport_size({"width": 1440, "height": 900})
    col = None
    st, look0 = cos(U, "GET", "/v1/me/loadout")
    worn0 = {k: (v or {}).get("item") for k, v in (look0.get("slots") or {}).items()}
    try:
        # 1. The designer publishes a priced pack.
        st, col = cos(D, "POST", "/v1/designer/collections", {"theme": "dawn", "name": {"en": f"Coin Dawn {TAG}", "vi": f"Bình minh Coin {TAG}"},
                                                             "colors": ["#fde68a", "#f59e0b"]})
        check("designer creates a collection", st == 200, (st, col))
        made = {}
        for slot, asset, rarity in [("avatar.frame", "pvfx/holy/halo-crown", "EPIC"), ("nameplate.base", "pvfx/holy/halo-crown", "EPIC"),
                                    ("community.entrance", "pvfx/holy/holy-nova", "LEGENDARY")]:
            st, it = cos(D, "POST", "/v1/designer/items", {"slot": slot, "rarity": rarity, "collection": col["slug"],
                                                          "name": {"en": f"{slot} {TAG}", "vi": f"{slot} {TAG}"}, "render": {"asset": asset, "colors": ["#fde68a"]}})
            assert st == 200, (st, it)
            made[slot] = it["slug"]
        st, pack = cos(D, "POST", f"/v1/designer/collections/{col['slug']}/sets", {"collection": col["slug"], "name": {"en": f"Coin pack {TAG}", "vi": f"Gói Coin {TAG}"},
                                                                                  "slots": made, "price": {"amount_minor": 49000, "currency": "VND"}})
        check("priced pack saved (49,000 đ)", st == 200 and pack["price"]["amount_minor"] == 49000, (st, pack))
        st, ws = cos(D, "GET", "/v1/designer/workspace")
        cur = next(c for c in ws["collections"] if c["slug"] == col["slug"])
        st, pub = cos(D, "POST", f"/v1/designer/collections/{col['slug']}/publish", {"expected_version": cur["version"]})
        check("collection published", st == 200 and pub["sets"] == 1, (st, pub))

        st, cat = cos(U, "GET", "/v1/catalog")
        listed = next((s for s in cat["sets"] if s["slug"] == pack["slug"]), None)
        check("Shop lists the pack at 129 Coins", listed is not None and listed["price_coins"] == 129 and listed["acquire"]["type"] == "PRICE", listed)

        # Make sure the buyer can afford it (simulated card top-up when short).
        st, w = gw(U, "GET", "commerce", "/v1/wallet")
        if w["balance"] < 129:
            st, o = gw(U, "POST", "commerce", "/v1/topups", {"package": "coin-350", "method": "CARD",
                       "card": {"number": "4242 4242 4242 4242", "cvc": "123", "name": "Pham An", "expiry": "12/30"}}, {"Idempotency-Key": f"e2e-packbuy-{TAG}"})
            assert o["state"] == "PAID", o
        st, w = gw(U, "GET", "commerce", "/v1/wallet")
        before = w["balance"]

        # 2. Buy from the pack dialog.
        U.goto(BASE + "/app/shop")
        U.add_style_tag(content="nextjs-portal{display:none!important}")
        card = U.locator("[data-testid=pack-card]", has_text=f"Coin pack {TAG}")
        expect(card).to_be_visible(timeout=30000)
        check("the card shows the Coin price", "129" in card.inner_text(), card.inner_text())
        card.click()
        U.locator("[data-testid=pack-dialog] [data-testid=pack-buy]").click()
        dlg = U.locator("[data-testid=pack-buy-dialog]")
        expect(dlg).to_be_visible(timeout=10000)
        expect(dlg.locator("[data-testid=pack-buy-balance]")).to_contain_text(re.compile(r"\d"), timeout=10000)
        U.screenshot(path=os.path.join(SHOTS, "confirm.png"))
        dlg.locator("[data-testid=pack-buy-confirm]").click()
        expect(dlg).to_be_hidden(timeout=20000)
        order = sql(f"SELECT id || '|' || state || '|' || price_coins FROM commerce.pack_orders WHERE pack_slug = '{pack['slug']}' ORDER BY created_at DESC LIMIT 1")
        oid, state, price = order.split("|")
        check("order COMPLETED at 129 Coins", state == "COMPLETED" and price == "129", order)
        st, w = gw(U, "GET", "commerce", "/v1/wallet")
        check("Coins debited once", w["balance"] == before - 129, (before, w["balance"]))
        check("saga COMPLETED: debit, grant, complete", sql(f"SELECT state || ':' || (SELECT count(*) FROM commerce.saga_steps s WHERE s.saga_id = i.id AND outcome = 'OK') "
                                                            f"FROM commerce.saga_instances i WHERE id = '{oid}'") == "COMPLETED:3")
        st, inv = cos(U, "GET", "/v1/me/inventory")
        mine = {x["item"] for x in inv["items"]}
        check("every item is in the inventory", set(made.values()) <= mine, made)
        check("grants recorded by order", sql(f"SELECT count(*) FROM cosmetics.grants WHERE grant_key LIKE 'order:{oid}:%' AND source_type = 'ORDER'") == "3")
        U.wait_for_timeout(1500)
        U.screenshot(path=os.path.join(SHOTS, "bought.png"))
        st, lo = cos(U, "GET", "/v1/me/loadout")
        worn = {v.get("item") for v in (lo.get("slots") or {}).values() if isinstance(v, dict)}
        check("the bought pack is worn", made["avatar.frame"] in worn or made["community.entrance"] in worn, lo.get("slots"))

        # 3. Refusals.
        st, again = gw(U, "POST", "commerce", "/v1/pack-orders", {"pack": pack["slug"]}, {"Idempotency-Key": f"e2e-again-{uuid.uuid4().hex}"})
        check("buying an owned pack: 409 already_owned", st == 409 and again["error"] == "already_owned", (st, again))
        st, ws = cos(D, "GET", "/v1/designer/workspace")
        cur = next(c for c in ws["collections"] if c["slug"] == col["slug"])
        st, _ = cos(D, "POST", f"/v1/designer/collections/{col['slug']}/retire", {"expected_version": cur["version"]})
        check("designer retires the collection", st == 204, st)
        col = None
        st, gone = gw(U, "POST", "commerce", "/v1/pack-orders", {"pack": pack["slug"]}, {"Idempotency-Key": f"e2e-gone-{uuid.uuid4().hex}"})
        check("a retired pack is not for sale (409)", st == 409 and gone["error"] in ("not_for_sale", "already_owned"), (st, gone))
        st, _ = gw(U, "GET", "commerce", f"/v1/pack-orders/{oid}")
        check("the buyer reads the order", st == 200, st)
        st, _ = gw(D, "GET", "commerce", f"/v1/pack-orders/{oid}")
        check("someone else's order is 404", st == 404, st)
    finally:
        # Put the buyer's previous look back (the bought pack was worn).
        st, lo = cos(U, "GET", "/v1/me/loadout")
        changed = {k: worn0.get(k) for k, v in (lo.get("slots") or {}).items() if (v or {}).get("item") != worn0.get(k)}
        if changed:
            st, _ = gw(U, "PUT", "cosmetics", "/v1/me/loadout", {"expected_version": lo["version"], "slots": changed})
            check("the buyer's previous look is restored", st == 200, st)
        if col:
            st, ws = cos(D, "GET", "/v1/designer/workspace")
            cur = next((c for c in ws["collections"] if c["slug"] == col["slug"]), None)
            if cur and cur["status"] == "PUBLISHED":
                cos(D, "POST", f"/v1/designer/collections/{col['slug']}/retire", {"expected_version": cur["version"]})
        b.close()

failed = [n for n, ok in results if not ok]
print(f"\n{len(results) - len(failed)}/{len(results)} passed")
if failed:
    print("failed:", failed)
