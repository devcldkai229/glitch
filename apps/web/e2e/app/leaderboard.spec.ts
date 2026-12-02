import { expect, test } from "@playwright/test";

/** Leaderboard (GL-ADR-047): every period and side, three podium spots, my place, Hall of Fame with rewards. */
test.skip(!process.env.E2E_EMAIL || !process.env.E2E_PASSWORD, "signed-in suite needs E2E_EMAIL / E2E_PASSWORD");

test("leaderboard: periods, sides, podium, my place and Hall of Fame", async ({ page }) => {
  const failed: string[] = [];
  page.on("response", (r) => {
    if (r.status() >= 400 && r.url().includes("/leaderboards")) failed.push(`${r.status()} ${r.url()}`);
  });
  await page.goto("/app/live/leaderboard");
  const board = page.locator("[data-testid=live-leaderboard]:visible").first();
  await expect(board).toBeVisible();
  for (const period of ["day", "week", "month", "all"]) {
    for (const side of ["creators", "supporters"]) {
      await page.locator(`[data-testid=leader-period-${period}]:visible`).click();
      await page.locator(`[data-testid=leader-side-${side}]:visible`).click();
      await expect(page.locator("[data-testid=leader-period-" + period + "]:visible")).toHaveAttribute("aria-selected", "true");
      // Either an empty state or exactly three podium spots (taken or open).
      const spots = page.locator("[data-testid=leader-podium]:visible, [data-testid=leader-podium-empty]:visible");
      const empty = page.getByText(/No gifts yet|Chưa có quà/).first();
      await expect(spots.first().or(empty)).toBeVisible();
      if (await spots.count()) expect(await spots.count()).toBe(3);
    }
  }
  // My place is always shown when the read model is up.
  await expect(page.locator("[data-testid=leader-me]:visible")).toBeVisible();
  const hall = page.locator("[data-testid=leader-hall]:visible");
  await expect(hall).toBeVisible();
  await page.locator("[data-testid=hall-period-month]:visible").click();
  await expect(page.locator("[data-testid=leader-rewards]:visible")).toContainText(/Coin/);
  expect(failed).toEqual([]);
});
