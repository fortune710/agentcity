import { expect, test } from "@playwright/test";

test("the city switcher is not covered by anything", async ({ page }) => {
  await page.route("**/api/cities", (route) =>
    route.fulfill({
      json: [
        { id: "c_1", name: "shop", live: true },
        { id: "c_2", name: "blog", live: true },
      ],
    }),
  );
  await page.goto("/");
  const select = page.locator(".city-switcher select");
  await expect(select).toBeVisible();
  await expect(page.locator(".hud")).toBeVisible();

  // A click lands on the topmost element, which has to be the switcher itself.
  await select.click({ trial: true, timeout: 5000 });
});
