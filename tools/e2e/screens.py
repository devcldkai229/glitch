"""Before/after screenshots of Home and Discover (owner request: redesign evidence).

Logs in with a demo account (password from the GLITCH_DEMO_PASSWORD env var,
never stored) and captures each page at desktop, laptop and phone widths.

  uv run --no-project --with playwright python tools/e2e/screens.py before
  uv run --no-project --with playwright python tools/e2e/screens.py after

Output: docs/screenshots/home-discover/<label>/<page>-<width>.png
"""

from __future__ import annotations

import os
import sys
from pathlib import Path

from playwright.sync_api import sync_playwright

BASE = os.environ.get("GLITCH_BASE_URL", "http://localhost:3000")
EMAIL = os.environ.get("GLITCH_DEMO_EMAIL", "pham.an@demo.glitch.test")
WIDTHS = {"1440": (1440, 900), "1024": (1024, 768), "390": (390, 844)}
PAGES = {
    "home": "/app",
    "discover": "/app/discover",
    "directory": "/app/discover/communities",
    "topic": "/app/discover/topics/tech.programming",
}


SCROLL_EXTRA = """() => {
  let extra = 0;
  for (const el of document.querySelectorAll('*')) {
    const st = getComputedStyle(el).overflowY;
    if ((st === 'auto' || st === 'scroll') && el.scrollHeight > el.clientHeight + 4) {
      extra = Math.max(extra, el.scrollHeight - el.clientHeight);
    }
  }
  return extra;
}"""


def chromium_path() -> str | None:
    root = Path.home() / "AppData/Local/ms-playwright"
    for exe in sorted(root.glob("chromium-*/chrome-win64/chrome.exe"), reverse=True):
        return str(exe)
    return None


def main() -> None:
    label = sys.argv[1] if len(sys.argv) > 1 else "after"
    password = os.environ.get("GLITCH_DEMO_PASSWORD")
    if not password:
        sys.exit("set GLITCH_DEMO_PASSWORD")
    out = Path(__file__).resolve().parents[2] / "docs" / "screenshots" / "home-discover" / label
    out.mkdir(parents=True, exist_ok=True)
    with sync_playwright() as p:
        browser = p.chromium.launch(headless=True, executable_path=chromium_path())
        for wname, (w, h) in WIDTHS.items():
            ctx = browser.new_context(viewport={"width": w, "height": h}, device_scale_factor=1)
            page = ctx.new_page()
            page.goto(f"{BASE}/login")
            page.get_by_role("button", name="Continue with email").click()
            page.fill("#login-email", EMAIL)
            page.fill("#login-password", password)
            page.get_by_role("button", name="Sign in", exact=False).last.click()
            page.wait_for_url(lambda u: "/login" not in u, timeout=30000)
            for name, path in PAGES.items():
                resp = page.goto(f"{BASE}{path}")
                if resp is not None and resp.status == 404:
                    print(f"skip {name} (404 at {path})")
                    continue
                page.add_style_tag(content="nextjs-portal{display:none!important}")
                page.wait_for_timeout(4500)  # data + images
                # The app scrolls inside its shell, not the document: grow the
                # viewport to the tallest scroll container so the capture shows
                # every section at the real layout width.
                page.evaluate("() => document.querySelectorAll('img[loading=lazy]').forEach(i => i.loading = 'eager')")
                extra = page.evaluate(SCROLL_EXTRA)
                page.set_viewport_size({"width": w, "height": min(h + extra, 16000)})
                page.wait_for_timeout(2500)
                page.screenshot(path=str(out / f"{name}-{wname}.png"))
                page.set_viewport_size({"width": w, "height": h})
                print(f"saved {name}-{wname}.png")
            ctx.close()
        browser.close()


if __name__ == "__main__":
    main()
