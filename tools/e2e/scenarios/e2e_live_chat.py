"""E2E GLITCH Live phase 2 (GL-ADR-045): the live chat on a real broadcast.
H hosts from the studio; V1 and V2 watch. Badges, replies quoted by the lane,
pin / unpin by the stage only, late joiner history + pin, @mention with
suggestions and highlight, emoji picker, who is chatting, smart scroll with a
new-messages pill, and a gift card with artwork. Test broadcasts are removed."""
import os
import re
import subprocess
import uuid

from playwright.sync_api import expect, sync_playwright

exec(open(os.path.join(os.path.dirname(__file__), "e2e_live_phase1.py"), encoding="utf-8").read().split("with sync_playwright() as p:")[0])
SHOTS = os.path.join(os.path.dirname(__file__), "live-phase2")
os.makedirs(SHOTS, exist_ok=True)
PREFIX = "E2E chat"


def say(pg, text):
    box = pg.locator("[data-testid=chat-input]")
    expect(box).to_be_enabled(timeout=20000)
    box.fill(text)
    box.press("Enter")
    pg.wait_for_timeout(1150)  # the lane allows one message per second


def line(pg, text):
    # Match the message body only (a reply's quote repeats the question).
    return pg.locator("[data-testid=chat-line]").filter(has=pg.locator("p.break-words", has_text=text)).last


with sync_playwright() as p:
    b = p.chromium.launch(headless=True, executable_path=EXE, args=[
        "--use-fake-device-for-media-stream", "--use-fake-ui-for-media-stream", "--autoplay-policy=no-user-gesture-required"])
    H = login(b, "adolf.textor@demo.glitch.test")
    V1 = login(b, "nguyen.my.tam@demo.glitch.test")
    V2 = login(b, "tran.nhu.my@demo.glitch.test")
    H.context.grant_permissions(["camera", "microphone"], origin=BASE)
    for pg in (H, V1, V2):
        pg.set_viewport_size({"width": 1600, "height": 950})
    st, me1 = gw(V1, "GET", "identity", "/me")
    handle1 = me1["handle"]

    bc = create(H, f"{PREFIX} {TAG}", "PORTRAIT", "entertainment.music")
    seat_and_start(H, bc["id"])
    V1.goto(BASE + f"/app/live/{bc['id']}")
    expect(V1.locator("[data-testid=chat-input]")).to_be_enabled(timeout=30000)

    # 1. A viewer asks; the host answers with a reply.
    q = f"Câu hỏi đầu tiên {TAG}"
    say(V1, q)
    hq = line(H, q)
    expect(hq).to_be_visible(timeout=10000)
    check("viewer line has no stage badge", hq.locator("[data-testid=chat-role]").count() == 0)
    hq.hover()
    hq.locator("[data-testid=chat-reply]").click()
    expect(H.locator("[data-testid=chat-replying]")).to_contain_text(q)
    say(H, "Trả lời nè")
    ans = line(V1, "Trả lời nè")
    expect(ans).to_be_visible(timeout=10000)
    check("host line wears the Host badge", ans.locator("[data-testid=chat-role]").inner_text().strip().lower() == "host")
    check("reply quotes the question", q in ans.locator("[data-testid=chat-reply-quote]").inner_text())

    # 2. The host pins the question; viewers cannot pin.
    hq.hover()
    hq.locator("[data-testid=chat-pin]").click()
    expect(V1.locator("[data-testid=chat-pinned]")).to_contain_text(q, timeout=10000)
    v1q = line(V1, q)
    v1q.hover()
    check("viewers have no pin action", v1q.locator("[data-testid=chat-pin]").count() == 0)

    # 3. A late joiner: history and the pin arrive with hello.
    V2.goto(BASE + f"/app/live/{bc['id']}")
    expect(V2.locator("[data-testid=chat-pinned]")).to_contain_text(q, timeout=30000)
    check("late joiner sees the recent history", line(V2, q).count() == 1 and line(V2, "Trả lời nè").count() == 1)

    # 4. @mention with suggestions; the mentioned viewer's line lights up.
    box = V2.locator("[data-testid=chat-input]")
    box.fill("@" + handle1[:2])
    expect(V2.locator("[data-testid=chat-mentions]")).to_be_visible(timeout=5000)
    V2.locator("[data-testid=chat-mentions] button").first.click()
    check("suggestion completes the handle", box.input_value().startswith("@" + handle1))
    box.type("xem nè")
    box.press("Enter")
    V2.wait_for_timeout(1200)
    ml = V1.locator("[data-testid=chat-line][data-mentions-me=true]")
    expect(ml).to_have_count(1, timeout=10000)
    check("mention is highlighted for the mentioned viewer", True)

    # 5. Emoji picker.
    V2.locator("[data-testid=chat-emoji-toggle]").click()
    V2.locator("[data-testid=chat-emoji] button").nth(18).click()
    check("emoji goes into the message", "🔥" in box.input_value(), box.input_value())
    box.press("Enter")
    V2.wait_for_timeout(1200)

    # 6. Who is chatting.
    V1.locator("[data-testid=chat-people-toggle]").click()
    people = V1.locator("[data-testid=chat-people] li")
    expect(people).to_have_count(3, timeout=5000)
    check("chatting list: host and both viewers", people.count() == 3)
    V1.screenshot(path=os.path.join(SHOTS, "chat-people.png"))
    V1.locator("[data-testid=chat-people-toggle]").click()

    # 7. Smart scroll: reading above, new lines raise a pill instead of jumping.
    for k in range(10):
        say(V2, f"tin số {k} {TAG}")
    V1.wait_for_timeout(800)
    V1.locator("[data-testid=live-chat-lines]").evaluate("el => { el.scrollTop = 0; el.dispatchEvent(new Event('scroll')); }")
    V1.wait_for_timeout(300)
    say(V2, "tin mới khi đang đọc")
    pill = V1.locator("[data-testid=chat-new]")
    expect(pill).to_be_visible(timeout=10000)
    top = V1.locator("[data-testid=live-chat-lines]").evaluate("el => el.scrollTop")
    check("reading position kept while new lines arrive", top < 40, top)
    pill.click()
    expect(pill).to_be_hidden(timeout=5000)

    # 8. A gift becomes a card with its artwork.
    st, gifts = gw(V1, "GET", "commerce", "/v1/gifts")
    cheap = next((g for g in gifts["items"] if g["sku"] == "spark-heart"), None)
    st, _ = gw(V1, "POST", "commerce", f"/v1/broadcasts/{bc['id']}/gifts", {"gift_id": cheap["id"], "quantity": 3}, {"Idempotency-Key": f"chat-{TAG}"})
    card = V2.locator("[data-testid=chat-gift]").last
    expect(card).to_be_visible(timeout=15000)
    V2.wait_for_timeout(1500)
    check("gift card: sender, gift and ×3 with artwork", "×3" in card.inner_text() and card.locator("canvas, img").count() >= 1, card.inner_text())
    V2.screenshot(path=os.path.join(SHOTS, "chat-viewer.png"))
    H.screenshot(path=os.path.join(SHOTS, "chat-host-studio.png"))

    # 9. Unpin.
    H.locator("[data-testid=chat-unpin]").click()
    expect(V1.locator("[data-testid=chat-pinned]")).to_have_count(0, timeout=10000)
    check("unpin clears the bar for everyone", V2.locator("[data-testid=chat-pinned]").count() == 0)

    gw(H, "POST", "broadcast", f"/v1/broadcasts/{bc['id']}/end")
    b.close()

out = subprocess.run(["uv", "run", "--no-project", "python", os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "..", "load", "cleanup.py"), PREFIX], capture_output=True, text=True)
check("test broadcasts deleted", sql(f"SELECT count(*) FROM broadcast.broadcasts WHERE title LIKE '{PREFIX}%'") == "0", out.stdout.strip()[-120:])
failed = [n for n, ok in results if not ok]
print(f"\n{len(results) - len(failed)}/{len(results)} passed")
if failed:
    print("failed:", failed)
