import { expect, test, type Page } from "@playwright/test";

/**
 * Smoke: what a signed-out visitor sees. Needs only the web server, so CI
 * runs it on `next start` without the services.
 */

function collectErrors(page: Page) {
  const errors: string[] = [];
  page.on("pageerror", (e) => errors.push(`pageerror: ${e.message}`));
  return errors;
}

test.beforeEach(async ({ page, baseURL }) => {
  await page.context().addCookies([{ name: "glitch_locale", value: "en", url: baseURL ?? "http://localhost:3000" }]);
});

test("landing renders its hero without runtime errors", async ({ page }) => {
  const errors = collectErrors(page);
  await page.goto("/");
  await expect(page.locator("h1").first()).toBeVisible();
  expect(errors).toEqual([]);
});

test("login offers Google and email sign-in", async ({ page }) => {
  const errors = collectErrors(page);
  await page.goto("/login");
  await expect(page.getByRole("button", { name: "Sign in with Google" })).toBeVisible();
  await page.getByRole("button", { name: "Continue with email" }).click();
  await expect(page.locator("#login-email")).toBeVisible();
  await expect(page.locator("#login-password")).toBeVisible();
  expect(errors).toEqual([]);
});

test("register page renders its form", async ({ page }) => {
  await page.goto("/register");
  await expect(page.locator("h1").first()).toBeVisible();
  await expect(page.locator("form").first()).toBeVisible();
});

test("the app is behind sign-in and keeps the target", async ({ page }) => {
  await page.goto("/app/live/leaderboard");
  await expect(page).toHaveURL(/\/login\?callbackUrl=/);
  expect(decodeURIComponent(page.url())).toContain("/app/live/leaderboard");
});

test("an unknown URL shows the GLITCH 404 page with a 404 status", async ({ page }) => {
  const res = await page.goto("/this-page-does-not-exist");
  expect(res?.status()).toBe(404);
  await expect(page.getByTestId("page-not-found")).toBeVisible();
  await expect(page.getByRole("link", { name: "Go to Home" })).toBeVisible();
});

test("security headers are set", async ({ request }) => {
  const res = await request.get("/login");
  const h = res.headers();
  expect(h["x-content-type-options"]).toBe("nosniff");
  expect(h["x-frame-options"]).toBe("DENY");
  expect(h["referrer-policy"]).toBe("strict-origin-when-cross-origin");
  expect(h["permissions-policy"]).toContain("camera=(self)");
});

test("Vietnamese locale renders Vietnamese copy", async ({ page, baseURL }) => {
  await page.context().addCookies([{ name: "glitch_locale", value: "vi", url: baseURL ?? "http://localhost:3000" }]);
  await page.goto("/login");
  await expect(page.getByRole("button", { name: "Đăng nhập với Google" })).toBeVisible();
});
