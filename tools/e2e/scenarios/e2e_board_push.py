"""E2E leaderboard push (GL-ADR-055) on a real broadcast: a viewer keeps the
leaderboard page open (its board socket to the live lane is up); another
viewer sends a gift; the page receives a data-free "board" hint within a few
seconds and refetches, showing the new Coins without waiting for its timer
(60 s while pushed). Test broadcasts are removed; gifts stay (ledger is
append-only).

  uv run --no-project --with playwright python tools/e2e/scenarios/e2e_board_push.py
"""
import json
import os
import subprocess
import time

from playwright.sync_api import sync_playwright

exec(open(os.path.join(os.path.dirname(__file__), "e2e_live_phase1.py"), encoding="utf-8").read().split("with sync_playwright() as p:")[0])
SHOTS = os.path.join(os.path.dirname(__file__), "out", "board-push")
os.makedirs(SHOTS, exist_ok=True)
PREFIX = "E2E board"

with sync_playwright() as p:
    b = p.chromium.launch(headless=True, executable_path=EXE, args=[
        "--use-fake-device-for-media-stream", "--use-fake-ui-for-media-stream"])
    H = login(b, "adolf.textor@demo.glitch.test")
    V1 = login(b, "nguyen.my.tam@demo.glitch.test")
    V2 = login(b, "tran.nhu.my@demo.glitch.test")
    H.context.grant_permissions(["camera", "microphone"], origin=BASE)
    for pg in (H, V1, V2):
        pg.set_viewport_size({"width": 1500, "height": 950})
    st, me_h = gw(H, "GET", "identity", "/me")
    gw(V1, "POST", "commerce", "/v1/wallet/daily-grant")
    st, gifts = gw(V1, "GET", "commerce", "/v1/gifts")
    heart = next(g for g in gifts["items"] if g["sku"] == "spark-heart")

    bc = create(H, f"{PREFIX} {TAG}", "PORTRAIT", "entertainment.music")
    seat_and_start(H, bc["id"])

    # V2 opens the leaderboard; record its board socket frames and refetches.
    frames, fetches = [], []

    def on_ws(ws):
        if "/live/board" in ws.url:
            ws.on("framereceived", lambda payload: frames.append((time.time(), payload)))

    V2.on("websocket", on_ws)
    V2.on("request", lambda r: fetches.append(time.time()) if "/leaderboards?" in r.url else None)
    V2.goto(BASE + "/app/live/leaderboard")
    V2.locator("[data-testid=live-leaderboard]:visible").first.wait_for(timeout=20000)
    until_hello = time.time() + 10
    while time.time() < until_hello and not any('"hello"' in str(f) for _, f in frames):
        V2.wait_for_timeout(250)
    check("the leaderboard page opens a board socket (hello)", any('"hello"' in str(f) for _, f in frames), frames)
    V2.wait_for_timeout(1500)

    def host_coins():
        st, lb = gw(V2, "GET", "commerce", "/v1/leaderboards?period=day&side=creators&limit=50")
        row = next((i for i in lb["items"] if i["user_id"] == me_h["id"]), None)
        return row["coins"] if row else 0

    before = host_coins()
    sent_at = time.time()
    n_fetch = len(fetches)
    st, _ = gw(V1, "POST", "commerce", f"/v1/broadcasts/{bc['id']}/gifts", {"gift_id": heart["id"], "quantity": 1}, {"Idempotency-Key": f"board-{TAG}"})
    check("gift sent", st in (200, 201), st)
    hint = None
    while time.time() < sent_at + 10 and hint is None:
        hint = next((t for t, f in frames if t >= sent_at and '"board"' in str(f)), None)
        V2.wait_for_timeout(200)
    check("a board hint arrives within 10 s of the gift", hint is not None, frames[-3:])
    if hint:
        check("the hint carries no data", all(json.loads(f) == {"type": "board"} for t, f in frames if t >= sent_at and '"board"' in str(f)))
        V2.wait_for_timeout(1500)
        check("the page refetched after the hint (not by its timer)", any(t >= hint for t in fetches[n_fetch:]), (len(fetches), n_fetch))
    check("the read model shows the new Coins", host_coins() >= before + heart["price"], (before, host_coins()))
    V2.screenshot(path=os.path.join(SHOTS, "leaderboard-after-push.png"))

    gw(H, "POST", "broadcast", f"/v1/broadcasts/{bc['id']}/end")
    b.close()

out = subprocess.run(["uv", "run", "--no-project", "python", os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "..", "load", "cleanup.py"), PREFIX], capture_output=True, text=True)
check("test broadcasts deleted", sql(f"SELECT count(*) FROM broadcast.broadcasts WHERE title LIKE '{PREFIX}%'") == "0", out.stdout.strip()[-120:])
failed = [n for n, ok in results if not ok]
print(f"\n{len(results) - len(failed)}/{len(results)} passed")
if failed:
    print("failed:", failed)
