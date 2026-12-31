import { afterEach, describe, expect, it, vi } from "vitest";
import { detectBrowser, logSceneInitialized, resetClientLogger } from "./clientLogger";

describe("clientLogger", () => {
  afterEach(() => {
    resetClientLogger();
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
  });

  it("posts renderer.scene_initialized with the required structured fields", async () => {
    const fetchMock = vi.fn().mockResolvedValue({ ok: true, status: 202 });
    vi.stubGlobal("fetch", fetchMock);
    vi.stubGlobal("navigator", { userAgent: "Mozilla/5.0 Chrome/120.0.0.0" });

    await logSceneInitialized({
      renderer: "webgl2",
      city_id: "cty_demo",
      building_count: 12,
      duration_ms: 18,
    });

    expect(fetchMock).toHaveBeenCalledTimes(1);
    const call = fetchMock.mock.calls[0];
    expect(call?.[0]).toBe("/api/client-logs");
    const init = call?.[1] as RequestInit;
    expect(init.method).toBe("POST");
    const rawBody = typeof init.body === "string" ? init.body : "";
    const body = JSON.parse(rawBody) as Record<string, unknown>;
    expect(body.event).toBe("renderer.scene_initialized");
    expect(body.renderer).toBe("webgl2");
    expect(body.browser).toBe("chromium");
    expect(body.city_id).toBe("cty_demo");
    expect(body.building_count).toBe(12);
    expect(body.duration_ms).toBe(18);
    expect(typeof body.session_id).toBe("string");
    expect(String(body.session_id).length).toBeGreaterThan(0);
  });

  it("maps user agents onto canonical browser ids", () => {
    expect(detectBrowser("Mozilla/5.0 Firefox/128.0")).toBe("firefox");
    expect(detectBrowser("Mozilla/5.0 Chrome/120.0.0.0 Safari/537.36")).toBe("chromium");
    expect(detectBrowser("Mozilla/5.0 Version/17.0 Safari/605.1.15")).toBe("safari");
    expect(detectBrowser("Mozilla/5.0 Edg/120.0.0.0")).toBe("edge");
    expect(detectBrowser("unknown-agent")).toBe("unknown");
  });

  it("swallows fetch failures without throwing", async () => {
    vi.stubGlobal("fetch", vi.fn().mockRejectedValue(new Error("offline")));
    await expect(
      logSceneInitialized({
        renderer: "webgl2",
        city_id: "cty_demo",
        building_count: 1,
        duration_ms: 3,
      }),
    ).resolves.toBeUndefined();
  });
});
