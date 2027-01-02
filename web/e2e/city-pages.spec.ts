import { expect, test, type Page } from "@playwright/test";

const id = "cty_0123456789abcdef01234567";

const building = (key: string, path: string, x: number) => ({
  id: key,
  path,
  districtId: "dst_core",
  pos: { x, z: 2 },
  footprint: { w: 2, d: 2 },
  lotStatus: "occupied",
  metrics: { loc: 120, bytes: 3000, language: "go", tier: "midrise" },
});

async function serveCity(page: Page, status: number, role = ""): Promise<void> {
  await page.route("**/v1/**", (route) => {
    const url = new URL(route.request().url());
    if (url.pathname === "/v1/auth/me") {
      return role
        ? route.fulfill({ json: { username: "octocat", avatarUrl: "" } })
        : route.fulfill({ status: 401, json: {} });
    }
    if (status !== 200) return route.fulfill({ status, json: {} });
    if (url.pathname.endsWith("/buildings")) {
      const buildings = {
        b_1: building("b_1", "core/pay.go", 2),
        b_2: building("b_2", "core/a.go", 6),
      };
      return route.fulfill({ json: { version: 1, buildings, next: "" } });
    }
    const districts = {
      dst_core: { id: "dst_core", path: "core", bounds: { x: 0, z: 0, w: 12, d: 8 } },
    };
    return route.fulfill({
      json: {
        name: "shop",
        visibility: "public",
        verification: "self_reported",
        role,
        version: 1,
        document: { grid: { unit: 1, roadWidth: 2 }, districts },
      },
    });
  });
}

test("a public city page renders the city in WebGL 2.0", async ({ page }) => {
  await serveCity(page, 200);
  await page.goto(`/c/${id}?renderer=webgl2`);
  await expect(page.getByRole("heading", { name: "shop" })).toBeVisible();
  await expect(page.getByTestId("verification-badge")).toContainText("Self-Reported");
  await expect(page.getByTestId("renderer-badge")).toHaveText("WebGL2");
  await expect(page.locator(".viewport canvas")).toBeVisible();
  await expect(page.getByText("2 buildings")).toBeVisible();
});

test("a private city page asks a stranger to sign in and names nothing", async ({ page }) => {
  await serveCity(page, 401);
  await page.goto(`/c/${id}`);
  await expect(page.getByRole("heading", { name: "This city is private" })).toBeVisible();
  await expect(page.getByRole("link", { name: "Sign in with GitHub" })).toHaveAttribute(
    "href",
    `/v1/auth/github/login?next=/c/${id}`,
  );
  await expect(page.locator("body")).not.toContainText("shop");
});

test("a member sees a teammate, and tells them where they point", async ({ page }) => {
  await serveCity(page, 200, "viewer");
  const heard: string[] = [];
  await page.routeWebSocket(`**/v1/cities/${id}/ws`, (socket) => {
    socket.onMessage((message) => heard.push(String(message)));
    socket.send(
      JSON.stringify({
        type: "presence.state",
        sessionId: "s1",
        userId: "usr_hubot",
        username: "hubot",
        avatarUrl: "",
        pos: { x: 4, z: 3 },
        focusedBuildingId: "b_2",
      }),
    );
  });
  const errors: string[] = [];
  page.on("pageerror", (error) => errors.push(error.message));
  await page.goto(`/c/${id}?renderer=webgl2`);
  await expect(page.getByRole("list", { name: "also here" })).toHaveText("hubot");
  await expect(page.locator(".viewport canvas")).toBeVisible();
  await expect(async () => {
    await page.mouse.move(500, 400);
    await page.mouse.move(520, 420);
    expect(heard.at(-1)).toContain('"presence.update","pos"');
  }).toPass();
  expect(errors).toEqual([]);
});
