"""Put N real broadcasts on air for a load run: each host is a headless
Chromium with a fake camera that joins its stage and goes live (LiveKit ->
Egress -> MediaMTX), exactly like a person in the studio.

  WS_PASSWORD=... uv run --no-project --with playwright python tools/load/host.py 2
  (writes OUT_DIR/rooms.json, stays on air until OUT_DIR/stop-hosts exists,
   then ends every broadcast and deletes the test rows)
"""
from __future__ import annotations

import json
import os
import re
import sys
import time
from pathlib import Path

from playwright.sync_api import expect, sync_playwright

sys.path.insert(0, os.path.dirname(__file__))
from common import OUT_DIR, ROOMS, TITLE_PREFIX  # noqa: E402
import cleanup  # noqa: E402

BASE = os.environ.get("BASE", "http://localhost:3000")
PW = os.environ["WS_PASSWORD"]
HOSTS = ["pham.an@demo.glitch.test", "vu.thu.phuong@demo.glitch.test", "ly.kim.hanh@demo.glitch.test", "adolf.textor@demo.glitch.test"]
EXE = str(sorted((Path.home() / "AppData/Local/ms-playwright").glob("chromium-*/chrome-win64/chrome.exe"))[-1])


def gw(pg, method, svc, path, body=None, headers=None):
    h = {"Origin": BASE, "Content-Type": "application/json"}
    h.update(headers or {})
    r = pg.request.fetch(f"{BASE}/api/gw/{svc}{path}", method=method, data=body, headers=h)
    try:
        return r.status, r.json()
    except Exception:  # noqa: BLE001
        return r.status, None


def login(b, email):
    ctx = b.new_context(viewport={"width": 1100, "height": 760})
    ctx.grant_permissions(["camera", "microphone"], origin=BASE)
    pg = ctx.new_page()
    pg.goto(BASE + "/login")
    pg.get_by_role("button", name="Continue with email").click()
    pg.fill("#login-email", email)
    pg.fill("#login-password", PW)
    pg.get_by_role("button", name="Sign in", exact=False).last.click()
    pg.wait_for_url(lambda u: "/login" not in u, timeout=60000)
    return pg


def main() -> None:
    n = max(1, min(int(sys.argv[1]) if len(sys.argv) > 1 else 1, len(HOSTS)))
    stop = OUT_DIR / "stop-hosts"
    stop.unlink(missing_ok=True)
    rooms = []
    with sync_playwright() as p:
        b = p.chromium.launch(headless=True, executable_path=EXE, args=[
            "--use-fake-device-for-media-stream", "--use-fake-ui-for-media-stream", "--autoplay-policy=no-user-gesture-required"])
        pages = []
        try:
            for i, email in enumerate(HOSTS[:n]):
                pg = login(b, email)
                st, mine = gw(pg, "GET", "broadcast", "/v1/me/broadcasts")
                for x in (mine or {}).get("items", []):
                    if x["state"] in ("DRAFT", "STARTING", "LIVE", "RECONNECTING"):
                        gw(pg, "POST", "broadcast", f"/v1/broadcasts/{x['id']}/end")
                st, bc = gw(pg, "POST", "broadcast", "/v1/broadcasts", {"origin_type": "PERSONAL", "title": f"{TITLE_PREFIX}room {i + 1}",
                                                                         "audience": "PUBLIC", "discoverable": False, "orientation": "PORTRAIT", "gifts_enabled": True})
                assert st == 201, (st, bc)
                pg.goto(BASE + f"/app/live/studio?id={bc['id']}")
                pg.get_by_role("button", name=re.compile("Join the stage|Lên sân khấu")).click()
                expect(pg.get_by_role("button", name=re.compile("Go live now|Bắt đầu phát"))).to_be_enabled(timeout=60000)
                pg.get_by_role("button", name=re.compile("Go live now|Bắt đầu phát")).click()
                expect(pg.locator("[data-testid=live-state]")).to_have_attribute("data-state", "LIVE", timeout=180000)
                st, pb = gw(pg, "POST", "broadcast", f"/v1/broadcasts/{bc['id']}/playback")
                rooms.append({"id": bc["id"], "host": email, "hls": pb["url"]})
                pages.append(pg)
                print(f"room {i + 1} LIVE {bc['id']}", flush=True)
            OUT_DIR.mkdir(parents=True, exist_ok=True)
            ROOMS.write_text(json.dumps(rooms), encoding="utf-8")
            print(f"{len(rooms)} rooms on air -> {ROOMS}; create {stop} to end", flush=True)
            while not stop.exists():
                time.sleep(2)
        finally:
            for pg, r in zip(pages, rooms):
                gw(pg, "POST", "broadcast", f"/v1/broadcasts/{r['id']}/end")
            b.close()
            time.sleep(2)
            cleanup.main()


if __name__ == "__main__":
    main()
