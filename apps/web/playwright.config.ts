import { defineConfig, devices } from "@playwright/test";

/**
 * Web E2E (Playwright Test).
 *
 * - `smoke`: public pages, redirects, 404 and headers. Needs only the web
 *   server, so CI runs it against `next start` with placeholder env.
 * - `app`: signed-in sweep of the real stack (`pnpm dev:up`). Runs when
 *   E2E_EMAIL and E2E_PASSWORD are set, skips otherwise.
 *
 *   pnpm --filter web e2e:smoke
 *   E2E_EMAIL=... E2E_PASSWORD=... pnpm --filter web e2e
 */
const PORT = Number(process.env.E2E_PORT ?? 3000);
const startServer = process.env.E2E_START_SERVER === "1";

export default defineConfig({
  testDir: "e2e",
  outputDir: "test-results",
  fullyParallel: false,
  workers: 1,
  retries: process.env.CI ? 1 : 0,
  timeout: 60_000,
  expect: { timeout: 15_000 },
  reporter: process.env.CI ? [["list"], ["html", { outputFolder: "e2e-report", open: "never" }]] : [["list"]],
  use: {
    baseURL: process.env.E2E_BASE_URL ?? `http://localhost:${PORT}`,
    trace: "retain-on-failure",
    screenshot: "only-on-failure",
  },
  projects: [
    { name: "smoke", testMatch: /smoke\/.*\.spec\.ts/, use: { ...devices["Desktop Chrome"] } },
    { name: "app-setup", testMatch: /app\/auth\.setup\.ts/ },
    {
      name: "app",
      testMatch: /app\/.*\.spec\.ts/,
      dependencies: ["app-setup"],
      use: { ...devices["Desktop Chrome"], viewport: { width: 1440, height: 900 }, storageState: "e2e/.auth/user.json" },
    },
  ],
  webServer: startServer
    ? {
        command: `pnpm start -p ${PORT}`,
        url: `http://localhost:${PORT}/login`,
        timeout: 120_000,
        reuseExistingServer: false,
      }
    : undefined,
});
