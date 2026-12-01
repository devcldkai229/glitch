"""E2E live moderation (GL-ADR-048) on a real broadcast. H hosts from the
studio; V1 and V2 watch. H times V1 out from the chat line menu (V1 cannot chat
and sees until when; the studio panel lists the timeout), lifts it (V1 chats
again at once), makes V1 a moderator (V1's role changes without reconnecting),
V1 deletes V2's message (it disappears for everyone and from a late joiner's
history), sets slow mode from the panel, and H removes the moderator. The test
broadcast is removed.

  uv run --no-project --with playwright python tools/e2e/scenarios/e2e_live_moderation.py
"""
import os
import subprocess

from playwright.sync_api import expect, sync_playwright

exec(open(os.path.join(os.path.dirname(__file__), "e2e_live_phase1.py"), encoding="utf-8").read().split("with sync_playwright() as p:")[0])
SHOTS = os.path.join(os.path.dirname(__file__), "out", "live-moderation")
os.makedirs(SHOTS, exist_ok=True)
PREFIX = "E2E mod"


def say(pg, text):
    box = pg.locator("[data-testid=chat-input]")
    expect(box).to_be_enabled(timeout=20000)
    box.fill(text)
    box.press("Enter")
    pg.wait_for_timeout(1150)  # one message per second


def line(pg, text):
    return pg.locator("[data-testid=chat-line]").filter(has=pg.locator("p.break-words", has_text=text)).last


def menu(pg, text, item):
    ln = line(pg, text)
    ln.hover()
    ln.locator("[data-testid=chat-mod-menu]").click()
    pg.locator(f"[data-testid={item}]:visible").click()


with sync_playwright() as p:
    b = p.chromium.launch(headless=True, executable_path=EXE, args=[
        "--use-fake-device-for-media-stream", "--use-fake-ui-for-media-stream", "--autoplay-policy=no-user-gesture-required"])
    H = login(b, "adolf.textor@demo.glitch.test")
    V1 = login(b, "nguyen.my.tam@demo.glitch.test")
    V2 = login(b, "tran.nhu.my@demo.glitch.test")
    H.context.grant_permissions(["camera", "microphone"], origin=BASE)
    for pg in (H, V1, V2):
        pg.set_viewport_size({"width": 1600, "height": 950})

    bc = create(H, f"{PREFIX} {TAG}", "PORTRAIT", "entertainment.music")
    seat_and_start(H, bc["id"])
    panel = H.locator("[data-testid=moderation-panel]")
    expect(panel).to_be_visible(timeout=20000)
    for v in (V1, V2):
        v.goto(BASE + f"/app/live/{bc['id']}")
        expect(v.locator("[data-testid=chat-input]")).to_be_enabled(timeout=30000)
    check("viewers have no moderation menu", V2.locator("[data-testid=chat-mod-menu]").count() == 0)

    # 1. Timeout from the chat line menu: V1 is muted at once and told until when.
    m1 = f"Tin của V1 {TAG}"
    say(V1, m1)
    expect(line(H, m1)).to_be_visible(timeout=10000)
    menu(H, m1, "chat-timeout-600")
    expect(V1.locator("[data-testid=chat-input]")).to_be_disabled(timeout=10000)
    check("V1 is told the mute and its end", "khoá chat đến" in V1.locator("body").inner_text().lower() or "muted until" in V1.locator("body").inner_text().lower())
    expect(panel.locator("[data-testid=restricted-row][data-action=TIMEOUT_CHAT]")).to_have_count(1, timeout=10000)
    H.screenshot(path=os.path.join(SHOTS, "studio-panel-timeout.png"))

    # 2. Lift it from the panel: V1 chats again without reloading.
    panel.locator("[data-testid=restricted-lift]").click()
    expect(V1.locator("[data-testid=chat-input]")).to_be_enabled(timeout=10000)
    expect(panel.locator("[data-testid=restricted-row]")).to_have_count(0, timeout=10000)
    check("lifted: panel empty and V1 can chat", True)

    # 3. V1 becomes a moderator (role changes on the open socket).
    menu(H, m1, "chat-make-mod")
    expect(panel.locator("[data-testid=moderator-row]")).to_have_count(1, timeout=10000)
    m2 = f"Tin của V2 cần xoá {TAG}"
    say(V2, m2)
    expect(line(V1, m2)).to_be_visible(timeout=10000)
    expect(V1.locator("[data-testid=chat-mod-menu]").first).to_be_attached(timeout=10000)
    check("the new moderator gets the menu without reconnecting", V1.locator("[data-testid=chat-mod-menu]").count() > 0)

    # 4. The moderator deletes V2's message: gone for everyone, and from history.
    menu(V1, m2, "chat-delete")
    expect(line(H, m2)).to_have_count(0, timeout=10000)
    expect(line(V2, m2)).to_have_count(0, timeout=10000)
    V2.reload()
    expect(V2.locator("[data-testid=chat-input]")).to_be_enabled(timeout=30000)
    V2.wait_for_timeout(1500)
    check("a deleted message is not replayed", line(V2, m2).count() == 0 and line(V2, m1).count() == 1)

    # 5. Slow mode from the panel reaches viewers.
    panel.locator("[data-testid=slow-10]").click()
    expect(panel.locator("[data-testid=slow-10]")).to_have_attribute("aria-checked", "true", timeout=10000)
    st, mod = gw(H, "GET", "broadcast", f"/v1/broadcasts/{bc['id']}/moderation")
    check("API: slow mode 10 s and one moderator", st == 200 and mod["slow_mode_seconds"] == 10 and len(mod["moderators"]) == 1, mod)
    st, _ = gw(V2, "GET", "broadcast", f"/v1/broadcasts/{bc['id']}/moderation")
    check("a viewer cannot read the panel (404)", st == 404, st)
    st, _ = gw(V2, "POST", "broadcast", f"/v1/broadcasts/{bc['id']}/moderators", {"user_id": mod["moderators"][0], "active": False})
    check("a viewer cannot change moderators (404)", st == 404, st)
    H.screenshot(path=os.path.join(SHOTS, "studio-panel.png"))
    V1.screenshot(path=os.path.join(SHOTS, "moderator-view.png"))

    # 6. The host removes the moderator.
    panel.locator("[data-testid=moderator-row] button").click()
    expect(panel.locator("[data-testid=moderator-row]")).to_have_count(0, timeout=10000)
    expect(V1.locator("[data-testid=chat-mod-menu]")).to_have_count(0, timeout=10000)
    check("a removed moderator loses the menu at once", V1.locator("[data-testid=chat-mod-menu]").count() == 0)

    gw(H, "POST", "broadcast", f"/v1/broadcasts/{bc['id']}/end")
    b.close()

out = subprocess.run(["uv", "run", "--no-project", "python", os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "..", "load", "cleanup.py"), PREFIX], capture_output=True, text=True)
check("test broadcasts deleted", sql(f"SELECT count(*) FROM broadcast.broadcasts WHERE title LIKE '{PREFIX}%'") == "0", out.stdout.strip()[-120:])
failed = [n for n, ok in results if not ok]
print(f"\n{len(results) - len(failed)}/{len(results)} passed")
if failed:
    print("failed:", failed)
