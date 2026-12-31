import { expect, test } from "@playwright/test";

test.use({
  launchOptions: {
    headless: true,
    args: ["--disable-unsafe-webgpu"],
  },
});

test("webgl2 5k benchmark stays within draw-call budget and can step quality down", async ({
  page,
}) => {
  await page.goto("/?renderer=webgl2&benchmark=5000");
  await expect(page.getByTestId("quality-badge")).toBeVisible();
  await expect(page.getByLabel("city hud")).toContainText("5000 buildings");
  const webgpuUsable = await page.evaluate(async () => {
    const gpu = (navigator as Navigator & { gpu?: { requestAdapter: () => Promise<unknown> } }).gpu;
    if (!gpu) return false;
    try {
      return Boolean(await gpu.requestAdapter());
    } catch {
      return false;
    }
  });
  expect(webgpuUsable).toBe(false);
  await expect
    .poll(
      async () =>
        page.evaluate(() => {
          const perf = window.__AGENTCITY_PERF__;
          if (!perf || perf.fps_avg <= 0) return 0;
          return perf.visible_buildings;
        }),
      { timeout: 8000 },
    )
    .toBeGreaterThanOrEqual(4000);
  const sample = await page.evaluate(() => {
    const canvas = document.querySelector("canvas");
    const gl = canvas?.getContext("webgl2") ?? canvas?.getContext("webgl");
    const dbg = gl?.getExtension("WEBGL_debug_renderer_info");
    const rendererName = dbg && gl ? String(gl.getParameter(dbg.UNMASKED_RENDERER_WEBGL)) : "";
    return { perf: window.__AGENTCITY_PERF__, rendererName };
  });
  expect(sample.perf).toBeTruthy();
  expect(sample.perf?.building_count).toBe(5000);
  expect(sample.perf?.visible_buildings ?? 0).toBeGreaterThanOrEqual(4000);
  expect(sample.perf?.draw_calls ?? 99).toBeLessThanOrEqual(35);
  expect(sample.perf?.fps_avg ?? 0).toBeGreaterThan(0);
  const softwareGl = /swiftshader|llvmpipe|softpipe/i.test(sample.rendererName);
  if (!softwareGl) {
    expect(sample.perf?.fps_avg ?? 0).toBeGreaterThanOrEqual(45);
  }

  await page.goto("/?renderer=webgl2&benchmark=5000&simulateFps=30");
  await expect(page.getByTestId("quality-badge")).toHaveText("high");
  await expect(page.getByTestId("quality-badge")).toHaveText("medium", { timeout: 6000 });
});
