import { expect, test } from "@playwright/test";

test("demo mode hides chrome and marks viewport", async ({ page }) => {
  await page.goto("/?demo=1");
  await expect(page.getByTestId("demo-mode")).toBeVisible();
  await expect(page.locator(".viewport")).toHaveAttribute("data-demo", "1");
  await expect(page.locator(".hud")).toHaveCount(0);
  await expect(page.locator("header.brand")).toHaveCount(0);
  await expect(page.getByRole("heading", { name: "AgentCity" })).toHaveCount(1);
});
