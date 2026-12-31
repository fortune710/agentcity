import { expect, test, type Page } from "@playwright/test";
import { appendFile, readdir, readFile, unlink, writeFile } from "node:fs/promises";
import path from "node:path";

const CITY_ROOT = process.env.AGENTCITY_E2E_CITY_ROOT ?? "";
const QUERY = "renderer=webgl2&weather=clear&reducedEffects=on";

async function cleanLiveEditFiles(root: string): Promise<void> {
  const entries = await readdir(root);
  await Promise.all(
    entries
      .filter((name) => /^live_edit_.*\.go$/.test(name))
      .map((name) => unlink(path.join(root, name))),
  );
}

function buildingCountFromHud(text: string): number {
  return Number(/(\d+) buildings/.exec(text)?.[1] ?? "0");
}

interface ClientLogPayload {
  event?: string;
  renderer?: string;
  reason?: string;
}

interface FrameSample {
  fps: number;
  drawCalls: number;
  rendererName: string;
}

function collectPageErrors(page: Page): string[] {
  const errors: string[] = [];
  page.on("pageerror", (err) => {
    errors.push(err.message);
  });
  page.on("console", (msg) => {
    if (msg.type() !== "error" && msg.type() !== "warning") return;
    const text = msg.text();
    if (/PCFSoftShadowMap has been removed/i.test(text)) return;
    if (/webgl|shader|framebuffer|GL_INVALID|CONTEXT_LOST/i.test(text) || msg.type() === "error") {
      errors.push(text);
    }
  });
  return errors;
}

async function waitForCity(page: Page): Promise<void> {
  await expect(page.getByTestId("renderer-badge")).toHaveText("WebGL2", { timeout: 15_000 });
  await expect(page.getByLabel("city hud")).toContainText(/[1-9]\d* buildings/, {
    timeout: 15_000,
  });
  await expect(page.locator("canvas")).toBeVisible();
  await expect(page.locator(".viewport")).toHaveAttribute("data-renderer", "webgl2");
}

async function sampleFrames(page: Page): Promise<FrameSample> {
  return page.evaluate(async () => {
    const canvas = document.querySelector("canvas");
    const gl = canvas?.getContext("webgl2") ?? canvas?.getContext("webgl");
    const dbg = gl?.getExtension("WEBGL_debug_renderer_info");
    const rendererName = dbg && gl ? String(gl.getParameter(dbg.UNMASKED_RENDERER_WEBGL)) : "";
    const started = performance.now();
    let frames = 0;
    await new Promise<void>((resolve) => {
      const tick = (now: number) => {
        frames += 1;
        if (now - started >= 2000) {
          resolve();
          return;
        }
        requestAnimationFrame(tick);
      };
      requestAnimationFrame(tick);
    });
    const elapsed = Math.max(1, performance.now() - started);
    const drawCalls =
      typeof window.__AGENTCITY_E2E_DRAW_CALLS__ === "function"
        ? window.__AGENTCITY_E2E_DRAW_CALLS__()
        : 0;
    return {
      fps: (frames * 1000) / elapsed,
      drawCalls,
      rendererName,
    };
  });
}

test.use({
  launchOptions: {
    args: ["--disable-unsafe-webgpu", "--use-gl=angle", "--use-angle=swiftshader"],
  },
});

test.describe("WebGL 2.0 fallback with WebGPU disabled", () => {
  test.beforeEach(async ({ page }) => {
    await page.addInitScript(() => {
      const counts = { calls: 0 };
      const wrap = (proto: object, name: string) => {
        const target = proto as Record<string, unknown>;
        const original = target[name];
        if (typeof original !== "function") return;
        target[name] = function wrapped(this: unknown, ...args: unknown[]) {
          counts.calls += 1;
          return (original as (...inner: unknown[]) => unknown).apply(this, args);
        };
      };
      wrap(WebGL2RenderingContext.prototype, "drawArrays");
      wrap(WebGL2RenderingContext.prototype, "drawElements");
      wrap(WebGL2RenderingContext.prototype, "drawArraysInstanced");
      wrap(WebGL2RenderingContext.prototype, "drawElementsInstanced");
      window.__AGENTCITY_E2E_DRAW_CALLS__ = () => counts.calls;
    });
  });

  test("renders the demo city on ?renderer=webgl2 with a WebGL2 HUD badge", async ({ page }) => {
    const errors = collectPageErrors(page);
    const logs: ClientLogPayload[] = [];
    page.on("request", (req) => {
      if (!req.url().includes("/api/client-logs") || req.method() !== "POST") return;
      try {
        logs.push(JSON.parse(req.postData() ?? "{}") as ClientLogPayload);
      } catch {
        logs.push({});
      }
    });

    const selected = page.waitForResponse(
      (res) =>
        res.url().includes("/api/client-logs") &&
        res.request().method() === "POST" &&
        (res.request().postData() ?? "").includes("renderer.selected"),
      { timeout: 15_000 },
    );

    await page.goto(`/?${QUERY}`);
    await waitForCity(page);
    const response = await selected;
    expect(response.status()).toBe(202);
    const payload = JSON.parse(response.request().postData() ?? "{}") as ClientLogPayload;
    expect(payload.event).toBe("renderer.selected");
    expect(payload.renderer).toBe("webgl2");
    expect(
      logs.some((entry) => entry.event === "renderer.selected" && entry.renderer === "webgl2"),
    ).toBe(true);

    const webgpuUsable = await page.evaluate(async () => {
      const gpu = (navigator as Navigator & { gpu?: { requestAdapter: () => Promise<unknown> } })
        .gpu;
      if (!gpu) return false;
      try {
        return Boolean(await gpu.requestAdapter());
      } catch {
        return false;
      }
    });
    expect(webgpuUsable).toBe(false);

    await page.waitForTimeout(750);
    expect(errors, errors.join("\n")).toEqual([]);
  });

  test("falls back to WebGL2 when WebGPU is disabled and no renderer query is set", async ({
    page,
  }) => {
    const errors = collectPageErrors(page);
    await page.goto("/?weather=clear&reducedEffects=on");
    await waitForCity(page);
    await page.waitForTimeout(500);
    expect(errors, errors.join("\n")).toEqual([]);
  });

  test("keeps a sized WebGL2 canvas attached to the demo city viewport", async ({ page }) => {
    await page.goto(`/?${QUERY}`);
    await waitForCity(page);
    await page.waitForTimeout(500);
    // Avoid pixel baselines — HUD chrome height and SwiftShader output differ across runners.
    // Proof screenshots/video live in the PR artifacts instead.
    const box = await page.locator("canvas").boundingBox();
    expect(box?.width ?? 0).toBeGreaterThan(100);
    expect(box?.height ?? 0).toBeGreaterThan(100);
    await expect(page.locator(".viewport")).toHaveAttribute("data-renderer", "webgl2");
  });

  test("records a draw-call and FPS sample within the WebGL2 budget", async ({ page }) => {
    await page.goto(`/?${QUERY}`);
    await waitForCity(page);
    await page.waitForTimeout(500);
    const sample = await sampleFrames(page);
    expect(sample.fps).toBeGreaterThan(0);
    expect(sample.drawCalls).toBeGreaterThan(0);
    const softwareGl = /swiftshader|llvmpipe|softpipe/i.test(sample.rendererName);
    if (!softwareGl) {
      expect(sample.fps).toBeGreaterThanOrEqual(45);
    }
  });

  test("applies a live file edit on the demo city fixture", async ({ page }) => {
    expect(CITY_ROOT, "AGENTCITY_E2E_CITY_ROOT must point at the demo city fixture").not.toBe("");
    await cleanLiveEditFiles(CITY_ROOT);
    await page.goto(`/?${QUERY}`);
    await waitForCity(page);
    const hud = page.getByLabel("city hud");
    await expect
      .poll(async () => buildingCountFromHud(await hud.innerText()), { timeout: 10_000 })
      .toBeGreaterThan(0);
    const beforeCount = buildingCountFromHud(await hud.innerText());

    const cityJsonPath = path.join(CITY_ROOT, ".agentcity", "city.json");
    const cityJson = JSON.parse(await readFile(cityJsonPath, "utf8")) as { cityId?: string };
    expect(cityJson.cityId).toBe("cty_demo");

    const extra = path.join(CITY_ROOT, `live_edit_${String(Date.now())}.go`);
    await writeFile(extra, "package demo\n\nfunc LiveEdit() {}\n", "utf8");
    await expect
      .poll(async () => buildingCountFromHud(await hud.innerText()), { timeout: 15_000 })
      .toBeGreaterThan(beforeCount);

    const afterAdd = buildingCountFromHud(await hud.innerText());
    await appendFile(path.join(CITY_ROOT, "main.go"), "\nfunc Edited() {}\n", "utf8");
    // Same-file edit must not invent a new building.
    await expect
      .poll(async () => buildingCountFromHud(await hud.innerText()), { timeout: 10_000 })
      .toBe(afterAdd);

    await expect(page.locator("canvas")).toBeVisible();
    await expect(page.locator(".viewport")).toHaveAttribute("data-renderer", "webgl2");
  });
});

declare global {
  interface Window {
    __AGENTCITY_E2E_DRAW_CALLS__?: () => number;
  }
}
