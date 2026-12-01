import { expect, test as setup } from "@playwright/test";

/** Signs in once with E2E_EMAIL / E2E_PASSWORD and saves the session for the `app` project. */
setup("sign in", async ({ page, baseURL }) => {
  const email = process.env.E2E_EMAIL;
  const password = process.env.E2E_PASSWORD;
  setup.skip(!email || !password, "E2E_EMAIL / E2E_PASSWORD not set: the signed-in suite needs the real stack");
  await page.context().addCookies([{ name: "glitch_locale", value: "en", url: baseURL ?? "http://localhost:3000" }]);
  await page.goto("/login");
  await page.getByRole("button", { name: "Continue with email" }).click();
  await page.locator("#login-email").fill(email!);
  await page.locator("#login-password").fill(password!);
  await page.locator("form").getByRole("button", { name: "Sign in" }).last().click();
  await page.waitForURL((u) => !u.pathname.startsWith("/login"), { timeout: 90_000 });
  await expect(page.locator("h1").first()).toBeVisible();
  await page.context().storageState({ path: "e2e/.auth/user.json" });
});
