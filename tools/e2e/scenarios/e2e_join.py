"""E2E: request to join an APPROVAL community, owner sees the name and approves.

Passwords come from the environment only.
"""
import json
import os
from pathlib import Path

from playwright.sync_api import sync_playwright

BASE = "http://localhost:3000"
SLUG = "late-night-movies"
REQUESTER = "adolf.textor@demo.glitch.test"
OWNER = "user2783@demo.glitch.test"
PW = os.environ["WS_PASSWORD"]
EXE = str(Path.home() / "AppData/Local/ms-playwright/chromium-1248/chrome-win64/chrome.exe")


def login(b, email):
    ctx = b.new_context(viewport={"width": 1440, "height": 900})
    pg = ctx.new_page()
    pg.goto(f"{BASE}/login")
    pg.get_by_role("button", name="Continue with email").click()
    pg.fill("#login-email", email)
    pg.fill("#login-password", PW)
    pg.locator("form").get_by_role("button", name="Sign in", exact=False).last.click()
    pg.wait_for_url(lambda u: "/login" not in u, timeout=30000)
    return ctx, pg


with sync_playwright() as p:
    b = p.chromium.launch(headless=True, executable_path=EXE)

    rctx, rq = login(b, REQUESTER)
    rq.goto(f"{BASE}/app/communities/{SLUG}")
    rq.wait_for_load_state("networkidle")
    btn = rq.get_by_role("button", name="Request to join")
    if btn.count():
        btn.first.click()
        rq.get_by_role("button", name="Confirm").click()
        rq.wait_for_timeout(2500)
    print("requester status text:", rq.get_by_role("status").all_inner_texts()[:2])

    octx, ow = login(b, OWNER)
    data = ow.request.get(f"{BASE}/api/community/workspaces/{SLUG}/join-requests?limit=50").json()
    print("owner sees:", json.dumps([(i["displayName"], i["handle"]) for i in data.get("items", [])], ensure_ascii=False))

    ow.goto(f"{BASE}/app/communities/{SLUG}/settings/join-requests")
    ow.wait_for_load_state("networkidle")
    ow.wait_for_timeout(1500)
    ow.screenshot(path=r"E:\glitch-worldseed\screenshots\after\join-requests-owner.png")
    approve = ow.get_by_role("button", name="Approve")
    print("approve buttons:", approve.count())
    if approve.count():
        approve.first.click()
        ow.wait_for_timeout(3000)
    data = ow.request.get(f"{BASE}/api/community/workspaces/{SLUG}/join-requests?limit=50").json()
    print("after approve pending:", len(data.get("items", [])))

    # Requester: rail/shell should list the community without a reload once realtime arrives.
    rq.wait_for_timeout(8000)
    shell = rq.request.get(f"{BASE}/api/bff/shell").json() if rq.request.get(f"{BASE}/api/bff/shell").ok else {}
    print("requester shell has community:", any(c.get("slug") == SLUG for c in shell.get("communities", [])))
    b.close()
