"""E2E message reports (GL-ADR-056) on the real stack, two accounts in one
community: A (owner, moderates every channel) and B (member).

B reports A's message from the message menu (reason + note) and gets the
"thanks" notice; reporting again says "already reported"; B cannot report
their own message (422) nor see the queue or decide (empty queue, 404). A opens
Settings → Moderation, sees the reported message with its reasons, dismisses
it; a second report is decided "Delete message" and B's channel shows the
message as deleted. Test data: the channel is archived and its reports are
removed afterwards.

  uv run --no-project --with playwright python tools/e2e/scenarios/e2e_message_report.py
"""
import json
import os
import re
import subprocess
import time
import uuid
from pathlib import Path

from playwright.sync_api import expect, sync_playwright

EXE = str(Path.home() / "AppData/Local/ms-playwright/chromium-1248/chrome-win64/chrome.exe")
BASE = "http://localhost:3000"
CID = "01a08233-e564-7ae8-b2a1-f1e36dad4e76"
SLUG = "hoi-deploy-khong-ngu-vinh"
OUT = Path(__file__).parent / "out" / "message-report"
OUT.mkdir(parents=True, exist_ok=True)
PSQL = ["docker", "exec", "glitch-postgres", "psql", "-U", "glitch", "-d", "glitch", "-tAc"]
results = []


def check(n, ok, d=""):
    results.append((n, bool(ok)))
    print(("PASS " if ok else "FAIL ") + n + (f"  {d}" if d and not ok else ""), flush=True)


def sql(q):
    return subprocess.run(PSQL + [q], capture_output=True, text=True, encoding="utf-8").stdout.strip()


def login(br, email):
    pg = br.new_context(viewport={"width": 1440, "height": 900}).new_page()
    pg.goto(f"{BASE}/login")
    pg.get_by_role("button", name="Continue with email").click()
    pg.fill("#login-email", email)
    pg.fill("#login-password", os.environ["WS_PASSWORD"])
    pg.locator("form").get_by_role("button", name="Sign in", exact=False).last.click()
    pg.wait_for_url(lambda u: "/login" not in u, timeout=30000)
    return pg


def api(pg, method, path, body=None):
    r = pg.request.fetch(f"{BASE}/api/messaging/{path}", method=method, data=json.dumps(body) if body is not None else None,
                         headers={"Content-Type": "application/json"})
    try:
        return r.status, r.json()
    except Exception:
        return r.status, None


def send(pg, ch, text):
    st, m = api(pg, "POST", f"channels/{ch}/messages", {"client_message_id": str(uuid.uuid4()), "body": text})
    assert st in (200, 201), (st, m)
    return m


with sync_playwright() as p:
    br = p.chromium.launch(headless=True, executable_path=EXE)
    A = login(br, "pham.an@demo.glitch.test")
    B = login(br, "vu.thu.phuong@demo.glitch.test")
    tag = uuid.uuid4().hex[:5]
    created = A.request.post(f"{BASE}/api/gw/community/v1/communities/{CID}/channels",
                             data={"name": f"report-e2e-{tag}", "channel_type": "TEXT"}).json()
    ch = created["id"]
    try:
        first = send(A, ch, f"Mua coin giá rẻ tại link lạ {tag}")
        second = send(A, ch, f"Tin nhắn thứ hai cần xoá {tag}")
        mine = send(B, ch, f"Tin của B {tag}")

        # 1. B reports A's first message from the menu.
        B.goto(f"{BASE}/app/communities/{SLUG}/channels/{ch}")
        B.add_style_tag(content="nextjs-portal{display:none!important}")
        row = B.get_by_text(f"Mua coin giá rẻ tại link lạ {tag}").first
        expect(row).to_be_visible(timeout=20000)
        row.hover()
        group = row.locator("xpath=ancestor::*[contains(concat(' ', normalize-space(@class), ' '), ' group ')][1]")
        group.get_by_role("button", name=re.compile("More actions|Thao tác khác")).first.click()
        B.locator("[data-testid=message-report]").click()
        dlg = B.locator("[data-testid=report-dialog]")
        expect(dlg).to_be_visible(timeout=5000)
        check("report dialog lists the reasons", dlg.locator("[data-testid^=report-reason-]").count() == 8)
        expect(B.locator("[data-testid=report-submit]")).to_be_disabled()
        B.locator("[data-testid=report-reason-OTHER]").click()
        check("OTHER needs a note before sending", B.locator("[data-testid=report-submit]").is_disabled())
        B.locator("[data-testid=report-reason-SPAM]").click()
        B.locator("[data-testid=report-note]").fill("Link lừa đảo")
        B.screenshot(path=str(OUT / "report-dialog.png"))
        B.locator("[data-testid=report-submit]").click()
        expect(dlg).to_be_hidden(timeout=10000)
        check("the report is stored (SPAM, note)", sql(f"SELECT reason || ':' || note FROM messaging.message_reports WHERE message_id = '{first['id']}'") == "SPAM:Link lừa đảo")

        st, again = api(B, "POST", f"channels/{ch}/messages/{first['id']}/reports", {"reason": "HATE"})
        check("reporting again: 200, already_reported, first reason kept", st == 200 and again["already_reported"] and again["reason"] == "SPAM", (st, again))
        st, own = api(B, "POST", f"channels/{ch}/messages/{mine['id']}/reports", {"reason": "SPAM"})
        check("own message: 422 OWN_MESSAGE", st == 422 and own["error"] == "OWN_MESSAGE", (st, own))
        st, bad = api(B, "POST", f"channels/{ch}/messages/{second['id']}/reports", {"reason": "NOPE"})
        check("unknown reason: 400", st == 400, st)
        st, q = api(B, "GET", f"communities/{CID}/reports")
        check("a member without MANAGE_MESSAGES sees an empty queue", st == 200 and q["items"] == [], (st, q))
        rid = sql(f"SELECT id FROM messaging.message_reports WHERE message_id = '{first['id']}'")
        st, _ = api(B, "POST", f"reports/{rid}/resolve", {"action": "DISMISS"})
        check("a member cannot decide (404)", st == 404, st)
        st, _ = api(B, "POST", f"channels/{ch}/messages/{second['id']}/reports", {"reason": "HARASSMENT"})
        check("B reports the second message", st == 201, st)

        # 2. A works the queue in Settings → Moderation.
        A.goto(f"{BASE}/app/communities/{SLUG}/settings/moderation")
        A.add_style_tag(content="nextjs-portal{display:none!important}")
        queue = A.locator("[data-testid=reports-queue]")
        expect(queue).to_be_visible(timeout=20000)
        items = queue.locator("[data-testid=report-item]")
        expect(items.filter(has_text=f"link lạ {tag}")).to_have_count(1, timeout=15000)
        it1 = items.filter(has_text=f"link lạ {tag}")
        check("the item shows the reason and the latest note", "Link lừa đảo" in it1.inner_text() and re.search("Spam", it1.inner_text(), re.I), it1.inner_text())
        A.screenshot(path=str(OUT / "queue.png"), full_page=True)
        it1.locator("[data-testid=report-dismiss]").click()
        expect(items.filter(has_text=f"link lạ {tag}")).to_have_count(0, timeout=10000)
        check("dismissed: closed in the database", sql(f"SELECT state FROM messaging.message_reports WHERE message_id = '{first['id']}'") == "DISMISSED")

        it2 = items.filter(has_text=f"thứ hai cần xoá {tag}")
        expect(it2).to_have_count(1, timeout=10000)
        btn = it2.locator("[data-testid=report-delete]")
        btn.click()
        check("delete asks for a second click (armed)", re.search("Confirm|Xác nhận", btn.inner_text()) is not None, btn.inner_text())
        btn.click()
        expect(queue.locator("[data-testid=reports-status]")).not_to_be_empty(timeout=10000)
        expect(items.filter(has_text=f"thứ hai cần xoá {tag}")).to_have_count(0, timeout=10000)
        check("delete: report ACTIONED, message tombstoned by a moderator",
              sql(f"SELECT r.state || ':' || m.status FROM messaging.message_reports r JOIN messaging.messages m ON m.id = r.message_id WHERE r.message_id = '{second['id']}'") == "ACTIONED:DELETED")
        A.locator("[data-testid=reports-tab-ACTIONED]").click()
        expect(queue.locator("[data-testid=report-item]").first).to_be_visible(timeout=10000)
        A.screenshot(path=str(OUT / "queue-actioned.png"), full_page=True)
        check("history tab shows the decision", queue.locator("[data-testid=report-item]").count() >= 1)

        st, gone = api(B, "GET", f"channels/{ch}/messages/{second['id']}")
        check("B sees the message as deleted", st == 200 and gone.get("deleted") is True, (st, gone))
    finally:
        st = A.request.post(f"{BASE}/api/gw/community/v1/channels/{ch}/archive", headers={"If-Match": f'"{created["version"]}"'}).status
        sql(f"DELETE FROM messaging.message_reports WHERE channel_id = '{ch}'")
        check("test channel archived and its reports removed", st in (200, 204) and sql(f"SELECT count(*) FROM messaging.message_reports WHERE channel_id = '{ch}'") == "0", st)
        br.close()

failed = [n for n, ok in results if not ok]
print(f"\n{len(results) - len(failed)}/{len(results)} passed")
if failed:
    print("failed:", failed)
