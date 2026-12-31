import { expect, test } from "@playwright/test";

test("webgl2 5k benchmark stays within draw-call budget and can step quality down", async ({
  page,
}) => {
  await page.goto("/?renderer=webgl2&benchmark=5000");
  await expect(page.getByTestId("quality-badge")).toBeVisible();
  await expect(page.getByLabel("city hud")).toContainText("5000 buildings");
  await page.waitForTimeout(2500);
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
