"""E2E GLITCH Live engagement (GL-ADR-046) on a real broadcast: the host sets a
gift goal in the studio; viewers see the goal bar fill as gifts arrive and the
'reached' state; top supporters rank the senders; the host ends the goal and it
leaves every viewer's stage; the daily / weekly leaderboards (page and Discovery
widget) rank the creator and the supporters. Test broadcasts are removed."""
import os
import re
import subprocess

from playwright.sync_api import expect, sync_playwright

exec(open(os.path.join(os.path.dirname(__file__), "e2e_live_phase1.py"), encoding="utf-8").read().split("with sync_playwright() as p:")[0])
SHOTS = os.path.join(os.path.dirname(__file__), "live-engage")
os.makedirs(SHOTS, exist_ok=True)
PREFIX = "E2E goal"

with sync_playwright() as p:
    b = p.chromium.launch(headless=True, executable_path=EXE, args=[
        "--use-fake-device-for-media-stream", "--use-fake-ui-for-media-stream", "--autoplay-policy=no-user-gesture-required"])
    H = login(b, "adolf.textor@demo.glitch.test")
    V1 = login(b, "nguyen.my.tam@demo.glitch.test")
    V2 = login(b, "tran.nhu.my@demo.glitch.test")
    H.context.grant_permissions(["camera", "microphone"], origin=BASE)
    for pg in (H, V1, V2):
        pg.set_viewport_size({"width": 1600, "height": 950})
    st, me_h = gw(H, "GET", "identity", "/me")
    st, me1 = gw(V1, "GET", "identity", "/me")
    st, me2 = gw(V2, "GET", "identity", "/me")
    for v in (V1, V2):
        gw(v, "POST", "commerce", "/v1/wallet/daily-grant")
    st, gifts = gw(V1, "GET", "commerce", "/v1/gifts")
    heart = next(g for g in gifts["items"] if g["sku"] == "spark-heart")
    price = heart["price"]

    bc = create(H, f"{PREFIX} {TAG}", "PORTRAIT", "entertainment.music")
    seat_and_start(H, bc["id"])

    # API rules first.
    st, _ = gw(V1, "PUT", "commerce", f"/v1/broadcasts/{bc['id']}/goal", {"title": "x", "target_coins": 10})
    check("a viewer cannot set the goal (404)", st == 404, st)
    st, _ = gw(H, "PUT", "commerce", f"/v1/broadcasts/{bc['id']}/goal", {"title": "", "target_coins": 10})
    check("an empty goal title is refused", st == 400, st)

    # 1. Host sets a goal made of gifts in the studio: 3 × heart + 1 × another gift.
    star = sorted((g for g in gifts["items"] if g["sku"] != "spark-heart"), key=lambda g: g["price"])[0]
    H.locator("#goal-title").fill(f"Mục tiêu {TAG}")
    H.locator(f"[data-testid=goal-gift][data-sku=spark-heart]").click()
    H.locator(f"[data-testid=goal-gift][data-sku={star['sku']}]").click()
    H.locator("[data-testid=goal-qty]").first.fill("3")
    check("picked gifts with their quantities", H.locator("[data-testid=goal-picked] li").count() == 2)
    H.screenshot(path=os.path.join(SHOTS, "studio-goal-gifts.png"))
    H.locator("[data-testid=goal-save]").click()
    expect(H.locator("[data-testid=goal-editor] [data-testid=live-goal]")).to_be_visible(timeout=10000)

    # 2. Viewers see each gift's progress; gifts fill it and rank the senders.
    V1.goto(BASE + f"/app/live/{bc['id']}")
    goal = V1.locator("[data-testid=live-goal]")
    expect(goal).to_be_visible(timeout=30000)
    items = goal.locator("[data-testid=live-goal-item]")
    expect(items).to_have_count(2, timeout=10000)
    check("viewer sees 0/3 and 0/1", "0/3" in items.nth(0).inner_text() and "0/1" in items.nth(1).inner_text(), [items.nth(i).inner_text() for i in range(2)])
    V2.goto(BASE + f"/app/live/{bc['id']}")
    expect(V2.locator("[data-testid=live-goal]")).to_be_visible(timeout=30000)
    gw(V1, "POST", "commerce", f"/v1/broadcasts/{bc['id']}/gifts", {"gift_id": heart["id"], "quantity": 3}, {"Idempotency-Key": f"goal-a-{TAG}"})
    expect(items.nth(0)).to_have_attribute("data-done", "true", timeout=15000)
    check("one gift met, the goal not yet", goal.get_attribute("data-reached") == "false" and "50%" in goal.inner_text(), goal.inner_text())
    st_star, _ = gw(V1, "POST", "commerce", f"/v1/broadcasts/{bc['id']}/gifts", {"gift_id": star["id"], "quantity": 1}, {"Idempotency-Key": f"goal-b-{TAG}"})
    st_v2, _ = gw(V2, "POST", "commerce", f"/v1/broadcasts/{bc['id']}/gifts", {"gift_id": heart["id"], "quantity": 1}, {"Idempotency-Key": f"goal-c-{TAG}"})
    check("gift sends accepted", st_star == 201 and st_v2 == 201, (st_star, st_v2))
    expect(goal).to_have_attribute("data-reached", "true", timeout=15000)
    fill = V1.locator("[data-testid=live-goal-fill]").evaluate("el => el.style.width")
    check("every gift met → 100% and reached", fill == "100%", fill)
    V1.wait_for_timeout(2600)  # after the one-time glow
    V1.screenshot(path=os.path.join(SHOTS, "watch-goal-gifts.png"))
    top = V1.locator("[data-testid=top-supporters]")
    expect(top).to_be_visible(timeout=10000)
    V1.locator("[data-testid=top-supporters-open]").click()
    rows = V1.locator("[data-testid=supporter-row]")
    expect(rows).to_have_count(2, timeout=10000)
    check("top supporters ranked by Coins: V1 then V2", me1["display_name"] in rows.nth(0).inner_text() and me2["display_name"] in rows.nth(1).inner_text(),
          [rows.nth(i).inner_text() for i in range(2)])
    V1.screenshot(path=os.path.join(SHOTS, "watch-goal-top.png"))
    st, board = gw(V2, "GET", "commerce", f"/v1/broadcasts/{bc['id']}/board")
    check("board API: items progress, no Coin target", board["goal"]["target_coins"] is None and [i["progress"] for i in board["goal"]["items"]] == [4, 1]
          and board["goal"]["reached"], board["goal"])

    # 2b. Replace it with a Coin goal from the studio.
    H.locator("[data-testid=goal-mode-coins]").click()
    H.locator("#goal-title").fill(f"Coin {TAG}")
    H.locator("#goal-target").fill(str(100 * price))
    H.locator("[data-testid=goal-save]").click()
    coins = V2.locator("[data-testid=live-goal-coins]")
    expect(coins).to_be_visible(timeout=15000)
    check("Coin goal starts from 0", "0/" in coins.inner_text(), coins.inner_text())

    # 3. The host ends the goal; it leaves the viewers' stage (lane frame).
    H.locator("[data-testid=goal-end]").click()
    expect(V2.locator("[data-testid=live-goal]")).to_have_count(0, timeout=10000)
    check("ended goal leaves every stage", V1.locator("[data-testid=live-goal]").count() == 0)

    # 4. Leaderboards.
    V1.goto(BASE + "/app/live/leaderboard")
    lb = V1.locator("[data-testid=live-leaderboard]:visible")
    expect(lb).to_be_visible(timeout=15000)
    expect(lb).to_contain_text(me_h["display_name"], timeout=10000)
    check("creators today include the host", me_h["display_name"] in lb.inner_text())
    V1.locator("[data-testid=leader-side-supporters]").click()
    expect(lb).to_contain_text(me1["display_name"], timeout=10000)
    check("supporters today include V1", me1["display_name"] in lb.inner_text())
    V1.locator("[data-testid=leader-period-week]").click()
    expect(lb).to_contain_text(me1["display_name"], timeout=10000)
    check("weekly supporters too", V1.locator("[data-testid=leader-podium]:visible").count() >= 1)
    V1.screenshot(path=os.path.join(SHOTS, "leaderboard.png"))
    st, lbapi = gw(V1, "GET", "commerce", "/v1/leaderboards?period=day&side=creators&limit=50")
    mine = next((x for x in lbapi["items"] if x["user_id"] == me_h["id"]), None)
    check("leaderboard API ranks the host by coins", mine is not None and mine["coins"] >= 4 * price, mine)
    st, _ = gw(V1, "GET", "commerce", "/v1/leaderboards?period=year&side=creators")
    check("unknown period is 400", st == 400, st)
    V1.goto(BASE + "/app/live")
    expect(V1.locator("[data-testid=live-discovery] [data-testid=live-leaderboard]")).to_be_visible(timeout=20000)
    check("Discovery shows today's leaderboard", True)
    V1.locator("[data-testid=live-discovery] [data-testid=live-leaderboard]").screenshot(path=os.path.join(SHOTS, "discover-leaderboard.png"))

    gw(H, "POST", "broadcast", f"/v1/broadcasts/{bc['id']}/end")
    b.close()

out = subprocess.run(["uv", "run", "--no-project", "python", os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "..", "load", "cleanup.py"), PREFIX], capture_output=True, text=True)
check("test broadcasts deleted", sql(f"SELECT count(*) FROM broadcast.broadcasts WHERE title LIKE '{PREFIX}%'") == "0", out.stdout.strip()[-120:])
failed = [n for n, ok in results if not ok]
print(f"\n{len(results) - len(failed)}/{len(results)} passed")
if failed:
    print("failed:", failed)
