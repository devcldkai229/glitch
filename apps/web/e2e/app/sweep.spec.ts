import { expect, test, type Page, type Response } from "@playwright/test";

/**
 * Signed-in sweep of every main screen on the real stack. Each page must load
 * without failed API calls, runtime errors, raw i18n keys or stray
 * "undefined" / "NaN", have a heading, and fit a 390 px phone without
 * sideways scrolling.
 */

test.skip(!process.env.E2E_EMAIL || !process.env.E2E_PASSWORD, "signed-in suite needs E2E_EMAIL / E2E_PASSWORD");

const ROUTES = [
  "/app",
  "/app/discover",
  "/app/discover/communities",
  "/app/glints",
  "/app/glints/collections",
  "/app/live",
  "/app/live/leaderboard",
  "/app/live/studio",
  "/app/shop",
  "/app/messages",
  "/app/messages/friends",
  "/app/notifications",
  "/app/notifications/settings",
  "/app/membership",
  "/app/profile",
  "/app/profile/edit",
  "/app/profile/decorate",
  "/app/profile/interests",
  "/app/profile/settings/account",
  "/app/profile/settings/appearance",
  "/app/profile/settings/privacy",
  "/app/profile/settings/sessions",
  "/app/profile/settings/notifications",
  "/app/profile/settings/blocked",
  "/app/profile/settings/membership",
  "/app/designer",
];

/**
 * Object storage in local dev is LocalStack S3, which forgets uploads when it
 * restarts (restore with `pnpm stickers:restore` / `pnpm s3:restore`); missing
 * files there are an environment state, not a page bug.
 */
const IGNORED = [
  /\/api\/stickers\/file\//,
  /\/api\/messaging\/attachments\/[^/]+\/url/,
  /\/api\/cosmetics\/assets\/.+\/sheet\.png/,
  /\/api\/glints\/media\//,
];
const RAW_KEY = /(?<![\w/.@-])[a-z][a-zA-Z]+(?:\.[a-zA-Z0-9]+){2,}(?![\w/.@-])/g;
const BAD_TEXT = /\b(undefined|NaN|Invalid Date|\[object Object\])\b/;

async function visit(page: Page, path: string) {
  const failed: string[] = [];
  const errors: string[] = [];
  const onResponse = (r: Response) => {
    if (r.status() >= 400 && !r.url().includes("/_next/") && !IGNORED.some((re) => re.test(r.url()))) {
      failed.push(`${r.status()} ${r.request().method()} ${new URL(r.url()).pathname}`);
    }
  };
  const onError = (e: Error) => errors.push(e.message);
  page.on("response", onResponse);
  page.on("pageerror", onError);
  await page.goto(path, { waitUntil: "domcontentloaded" });
  await page.waitForLoadState("networkidle", { timeout: 15_000 }).catch(() => {});
  await page.waitForTimeout(800);
  page.off("response", onResponse);
  page.off("pageerror", onError);
  return { failed, errors };
}

for (const path of ROUTES) {
  test(`page ${path} is clean`, async ({ page }) => {
    const { failed, errors } = await visit(page, path);
    expect(page.url(), "stays signed in").not.toContain("/login");
    expect(failed, "failed API calls").toEqual([]);
    expect(errors, "runtime errors").toEqual([]);
    await expect(page.locator("h1").first()).toBeVisible();
    const text = await page.locator("body").innerText();
    const keys = (text.match(RAW_KEY) ?? []).filter((k) => !/\.(com|vn|test|io|app|png|jpg|webp|svga|mp4|net|org|gg)\b/.test(k));
    expect(keys, "raw i18n keys").toEqual([]);
    expect(text).not.toMatch(BAD_TEXT);
  });
}

test("every page fits a 390 px phone", async ({ page }) => {
  test.setTimeout(240_000);
  await page.setViewportSize({ width: 390, height: 844 });
  const wide: string[] = [];
  for (const path of ROUTES) {
    await visit(page, path);
    const over = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
    if (over > 2) wide.push(`${path} (+${over}px)`);
  }
  expect(wide).toEqual([]);
});

test("an unknown app URL shows the 404 page", async ({ page }) => {
  const res = await page.goto("/app/this-does-not-exist");
  expect(res?.status()).toBe(404);
  await expect(page.getByTestId("page-not-found")).toBeVisible();
});

test("a community's screens load", async ({ page }) => {
  await page.goto("/app");
  const link = page.locator('a[href^="/app/communities/"]').first();
  await link.waitFor({ timeout: 15_000 }).catch(() => {});
  const href = await link.getAttribute("href").catch(() => null);
  test.skip(!href, "the account has no community");
  const slug = href!.split("/")[3];
  for (const sub of ["overview", "members", "glints", "settings"]) {
    const { failed, errors } = await visit(page, `/app/communities/${slug}/${sub}`);
    expect(failed, `${sub}: failed API calls`).toEqual([]);
    expect(errors, `${sub}: runtime errors`).toEqual([]);
  }
});
