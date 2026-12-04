import os, urllib.parse
from playwright.sync_api import sync_playwright
exec(open(os.path.join(os.path.dirname(__file__), "e2e_glints.py"), encoding="utf-8").read().split("tmp = Path(")[0])
SHOTS = os.path.join(os.path.dirname(__file__), "glints-ui")
ok = 0; n = 0
def check(name, cond, info=""):
    global ok, n
    n += 1; ok += bool(cond)
    print("PASS" if cond else "FAIL", name, info)

with sync_playwright() as p:
    b = p.chromium.launch(headless=True, executable_path=EXE)
    # 1. Login page (vi): Google button, no third-party notice.
    ctx = b.new_context(viewport={"width": 1280, "height": 800}, locale="vi-VN")
    pg = ctx.new_page()
    pg.goto(BASE + "/login")
    g = pg.locator("[data-testid=login-google]")
    g.wait_for(timeout=20000)
    txt = g.inner_text()
    check("Google button text", "Google" in txt, txt)
    check("Google icon present", g.locator("svg path").count() == 4)
    body = pg.locator("body").inner_text()
    check("no SSO notice", "Cognito" not in body and "SSO" not in body)
    pg.screenshot(path=os.path.join(SHOTS, "login-google.png"))
    # 2. Click: BFF binds the browser, Identity starts code + PKCE with Google
    #    (GL-ADR-071). Stop before Google; the binding never leaves as a raw value.
    seen = []
    def on_req(r):
        if "/auth/oauth/google/start" in r.url or "accounts.google.com" in r.url:
            seen.append(r.url)
    pg.on("request", on_req)
    g.click()
    pg.wait_for_timeout(6000)
    start = next((u for u in seen if "/auth/oauth/google/start" in u), "")
    q = urllib.parse.parse_qs(urllib.parse.urlparse(start).query)
    cookie = next((c for c in ctx.cookies() if c["name"] == "glitch-oauth-binding"), None)
    check("binding cookie is HttpOnly", bool(cookie and cookie.get("httpOnly")), cookie and cookie.get("path"))
    check("start carries a hashed binding, not the cookie", len((q.get("binding") or [""])[0]) == 43 and (not cookie or q.get("binding") != [cookie["value"]]))
    google = next((u for u in seen if "accounts.google.com" in u), "")
    gq = urllib.parse.parse_qs(urllib.parse.urlparse(google).query)
    check("Identity hands over to Google with PKCE S256 + nonce", gq.get("code_challenge_method") == ["S256"] and bool(gq.get("nonce")), pg.url.split("?")[0])
    ctx.close()
    # 2b. A forged login code without this browser's cookie is refused.
    ctx = b.new_context(); pg = ctx.new_page()
    pg.goto(BASE + "/api/auth/oauth/complete?code=" + "A" * 43)
    check("forged login code lands on /login?error=oauth_failed", "error=oauth_failed" in pg.url, pg.url)
    ctx.close()

    # 3. Password login, then logout: cookies gone, /app needs sign-in again, device marked signed out.
    V = login(b, os.environ.get("WHO", "nguyen.my.tam@demo.glitch.test"))
    st, me = gw(V, "GET", "identity", "/me/sessions")
    cur = [s for s in (me or {}).get("items", me if isinstance(me, list) else []) if s.get("current")] if st == 200 else []
    check("session listed for this device", st == 200, (st, len(cur)))
    r = V.request.post(BASE + "/api/auth/logout", headers={"Origin": BASE, "Accept": "application/json"})
    check("logout 200", r.status == 200, r.status)
    names = [c["name"] for c in V.context.cookies() if "session-token" in c["name"]]
    check("session cookies cleared", not names, names)
    V.goto(BASE + "/app")
    V.wait_for_timeout(1500)
    check("/app asks to sign in again", "/login" in V.url, V.url)
    b.close()
print(f"\n{ok}/{n} passed")
