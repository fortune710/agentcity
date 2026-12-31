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

interface BuildingUpdatedPayload {
  buildingId?: string;
  newLoc?: number;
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

async function waitForSizedCanvas(page: Page): Promise<void> {
  await expect
    .poll(
      async () => {
        const box = await page.locator("canvas").boundingBox();
        return Math.min(box?.width ?? 0, box?.height ?? 0);
      },
      { timeout: 10_000 },
    )
    .toBeGreaterThan(100);
}

async function sampleFrames(page: Page): Promise<FrameSample> {
  return page.evaluate(async () => {
    const canvas = document.querySelector("canvas");
    const gl = canvas?.getContext("webgl2") ?? canvas?.getContext("webgl");
    const dbg = gl?.getExtension("WEBGL_debug_renderer_info");
    const rendererName = dbg && gl ? String(gl.getParameter(dbg.UNMASKED_RENDERER_WEBGL)) : "";
    const readDraws = () =>
      typeof window.__AGENTCITY_E2E_DRAW_CALLS__ === "function"
        ? window.__AGENTCITY_E2E_DRAW_CALLS__()
        : 0;
    const readFrames = () =>
      typeof window.__AGENTCITY_E2E_FRAME_COUNT__ === "function"
        ? window.__AGENTCITY_E2E_FRAME_COUNT__()
        : 0;
    const drawsBefore = readDraws();
    const framesBefore = readFrames();
    const started = performance.now();
    await new Promise<void>((resolve) => {
      window.setTimeout(() => {
        resolve();
      }, 2000);
    });
    const elapsed = Math.max(1, performance.now() - started);
    const drawDelta = Math.max(0, readDraws() - drawsBefore);
    const frameDelta = Math.max(0, readFrames() - framesBefore);
    return {
      fps: (frameDelta * 1000) / elapsed,
      drawCalls: drawDelta,
      rendererName,
    };
  });
}

async function armBuildingUpdatedListener(
  page: Page,
  buildingId: string,
  previousLoc: number,
): Promise<void> {
  await page.evaluate(
    ({ id, prevLoc }) => {
      window.__AGENTCITY_E2E_UPDATE_LISTENER_READY__ = false;
      const sockets = window.__AGENTCITY_E2E_SOCKETS__ ?? [];
      const sock = sockets[sockets.length - 1];
      if (!sock) {
        throw new Error("no tracked websocket for building.updated");
      }
      window.__AGENTCITY_E2E_BUILDING_UPDATED__ = new Promise<BuildingUpdatedPayload>(
        (resolve, reject) => {
          let timer = 0;
          const onMessage = (ev: MessageEvent) => {
            try {
              const env = JSON.parse(String(ev.data)) as {
                type?: string;
                payload?: BuildingUpdatedPayload;
              };
              if (env.type !== "building.updated") return;
              const payload = env.payload ?? {};
              if (payload.buildingId !== id) return;
              if (typeof payload.newLoc !== "number" || payload.newLoc === prevLoc) return;
              window.clearTimeout(timer);
              sock.removeEventListener("message", onMessage);
              resolve(payload);
            } catch {
              /* ignore malformed */
            }
          };
          timer = window.setTimeout(() => {
            sock.removeEventListener("message", onMessage);
            reject(new Error(`timed out waiting for building.updated ${id}`));
          }, 15_000);
          sock.addEventListener("message", onMessage);
          window.__AGENTCITY_E2E_UPDATE_LISTENER_READY__ = true;
        },
      );
    },
    { id: buildingId, prevLoc: previousLoc },
  );
}

async function waitForArmedBuildingUpdated(page: Page): Promise<BuildingUpdatedPayload> {
  return page.evaluate(() => {
    const pending = window.__AGENTCITY_E2E_BUILDING_UPDATED__;
    if (!pending) {
      throw new Error("building.updated listener was not armed");
    }
    return pending;
  });
}

test.use({
  launchOptions: {
    // Chromium's --disable-unsafe-webgpu is ineffective in current builds; hide navigator.gpu instead.
    args: ["--use-gl=angle", "--use-angle=swiftshader"],
  },
});

test.describe("WebGL 2.0 fallback with WebGPU disabled", () => {
  test.beforeEach(async ({ page }) => {
    await page.addInitScript(() => {
      Object.defineProperty(Navigator.prototype, "gpu", {
        configurable: true,
        get() {
          return undefined;
        },
      });

      const counts = { calls: 0, frames: 0, countedThisFrame: false };
      const markFrame = () => {
        counts.countedThisFrame = false;
        requestAnimationFrame(markFrame);
      };
      requestAnimationFrame(markFrame);

      const wrap = (proto: object, name: string) => {
        const target = proto as Record<string, unknown>;
        const original = target[name];
        if (typeof original !== "function") return;
        target[name] = function wrapped(this: unknown, ...args: unknown[]) {
          counts.calls += 1;
          if (!counts.countedThisFrame) {
            counts.frames += 1;
            counts.countedThisFrame = true;
          }
          return (original as (...inner: unknown[]) => unknown).apply(this, args);
        };
      };
      wrap(WebGL2RenderingContext.prototype, "drawArrays");
      wrap(WebGL2RenderingContext.prototype, "drawElements");
      wrap(WebGL2RenderingContext.prototype, "drawArraysInstanced");
      wrap(WebGL2RenderingContext.prototype, "drawElementsInstanced");
      window.__AGENTCITY_E2E_DRAW_CALLS__ = () => counts.calls;
      window.__AGENTCITY_E2E_FRAME_COUNT__ = () => counts.frames;

      const OriginalWebSocket = window.WebSocket;
      const tracked: WebSocket[] = [];
      window.__AGENTCITY_E2E_SOCKETS__ = tracked;
      window.WebSocket = class extends OriginalWebSocket {
        constructor(url: string | URL, protocols?: string | string[]) {
          super(url, protocols);
          tracked.push(this);
        }
      };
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
    expect(errors, errors.join("\n")).toEqual([]);
  });

  test("falls back to WebGL2 when WebGPU is disabled and no renderer query is set", async ({
    page,
  }) => {
    const errors = collectPageErrors(page);
    const selected = page.waitForResponse(
      (res) =>
        res.url().includes("/api/client-logs") &&
        res.request().method() === "POST" &&
        (res.request().postData() ?? "").includes("renderer.selected"),
      { timeout: 15_000 },
    );
    await page.goto("/?weather=clear&reducedEffects=on");
    await waitForCity(page);
    const response = await selected;
    const payload = JSON.parse(response.request().postData() ?? "{}") as ClientLogPayload;
    expect(payload.event).toBe("renderer.selected");
    expect(payload.renderer).toBe("webgl2");
    expect(payload.reason).toBe("webgpu_absent");
    expect(errors, errors.join("\n")).toEqual([]);
  });

  test("keeps a sized WebGL2 canvas attached to the demo city viewport", async ({ page }) => {
    await page.goto(`/?${QUERY}`);
    await waitForCity(page);
    await waitForSizedCanvas(page);
    await expect(page.locator(".viewport")).toHaveAttribute("data-renderer", "webgl2");
  });

  test("records a draw-call and FPS sample within the WebGL2 budget", async ({ page }) => {
    await page.goto(`/?${QUERY}`);
    await waitForCity(page);
    await waitForSizedCanvas(page);
    const sample = await sampleFrames(page);
    expect(sample.fps).toBeGreaterThan(0);
    expect(sample.drawCalls).toBeGreaterThan(0);
    const softwareGl = /swiftshader|llvmpipe|softpipe/i.test(sample.rendererName);
    if (!softwareGl) {
      expect(sample.fps).toBeGreaterThanOrEqual(45);
    }
  });

  test("applies a live file edit on the demo city fixture", async ({ page }) => {
    test.setTimeout(90_000);
    expect(test.info().timeout).toBeGreaterThanOrEqual(90_000);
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
    const cityJson = JSON.parse(await readFile(cityJsonPath, "utf8")) as {
      cityId?: string;
      buildings?: Array<{ id: string; path?: string; loc?: number }>;
    };
    expect(cityJson.cityId).toBe("cty_demo");
    const mainBuilding = cityJson.buildings?.find((b) => b.path === "main.go");
    expect(mainBuilding?.id).toBeTruthy();
    const mainId = mainBuilding!.id;
    const mainLoc = mainBuilding!.loc ?? 0;

    const extra = path.join(CITY_ROOT, `live_edit_${String(Date.now())}.go`);
    await writeFile(extra, "package demo\n\nfunc LiveEdit() {}\n", "utf8");
    await expect
      .poll(async () => buildingCountFromHud(await hud.innerText()), { timeout: 15_000 })
      .toBeGreaterThan(beforeCount);

    const afterAdd = buildingCountFromHud(await hud.innerText());
    await armBuildingUpdatedListener(page, mainId, mainLoc);
    await expect
      .poll(
        async () => page.evaluate(() => window.__AGENTCITY_E2E_UPDATE_LISTENER_READY__ === true),
        {
          timeout: 5_000,
        },
      )
      .toBe(true);
    await appendFile(path.join(CITY_ROOT, "main.go"), "\nfunc Edited() {}\n", "utf8");
    const payload = await waitForArmedBuildingUpdated(page);
    expect(payload.buildingId).toBe(mainId);
    expect(payload.newLoc).not.toBe(mainLoc);
    // Same-file edit must not invent a new building.
    expect(buildingCountFromHud(await hud.innerText())).toBe(afterAdd);

    await expect(page.locator("canvas")).toBeVisible();
    await expect(page.locator(".viewport")).toHaveAttribute("data-renderer", "webgl2");
  });
});

declare global {
  interface Window {
    __AGENTCITY_E2E_DRAW_CALLS__?: () => number;
    __AGENTCITY_E2E_FRAME_COUNT__?: () => number;
    __AGENTCITY_E2E_SOCKETS__?: WebSocket[];
    __AGENTCITY_E2E_UPDATE_LISTENER_READY__?: boolean;
    __AGENTCITY_E2E_BUILDING_UPDATED__?: Promise<BuildingUpdatedPayload>;
  }
}
