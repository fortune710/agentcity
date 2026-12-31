import { afterEach, describe, expect, it, vi } from "vitest";
import { createAdaptiveQuality } from "./adaptiveQuality";
import { resetClientLogger } from "../../state/clientLogger";

describe("adaptiveQuality", () => {
  afterEach(() => {
    resetClientLogger();
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
  });

  it("does not step down until rolling FPS stays below 40 for 3 seconds", () => {
    const quality = createAdaptiveQuality({ initial: "high" });
    expect(quality.sample(32, 0).steppedDown).toBe(false);
    expect(quality.sample(32, 2999).steppedDown).toBe(false);
    expect(quality.getTier()).toBe("high");
    const result = quality.sample(32, 3000);
    expect(result.steppedDown).toBe(true);
    expect(result.tier).toBe("medium");
    expect(quality.getTier()).toBe("medium");
  });

  it("resets the step-down timer when FPS recovers above 40 before 3 seconds", () => {
    const quality = createAdaptiveQuality({ initial: "high" });
    quality.sample(30, 0);
    quality.sample(30, 2000);
    quality.sample(48, 2100);
    expect(quality.sample(30, 5000).steppedDown).toBe(false);
    expect(quality.getTier()).toBe("high");
  });

  it("steps down through medium to low and never below low", () => {
    const quality = createAdaptiveQuality({ initial: "high" });
    quality.sample(20, 0);
    expect(quality.sample(20, 3000).tier).toBe("medium");
    quality.sample(20, 3100);
    expect(quality.sample(20, 6100).tier).toBe("low");
    quality.sample(20, 6200);
    expect(quality.sample(20, 9200).steppedDown).toBe(false);
    expect(quality.getTier()).toBe("low");
  });

  it("steps up only after FPS stays above 55 (hysteresis)", () => {
    const quality = createAdaptiveQuality({ initial: "low" });
    expect(quality.sample(50, 0).steppedUp).toBe(false);
    expect(quality.sample(54, 3000).steppedUp).toBe(false);
    expect(quality.getTier()).toBe("low");
    quality.sample(56, 3100);
    expect(quality.sample(56, 6099).steppedUp).toBe(false);
    const up = quality.sample(56, 6100);
    expect(up.steppedUp).toBe(true);
    expect(up.tier).toBe("medium");
  });

  it("holds the current tier inside the 40–55 FPS hysteresis band", () => {
    const quality = createAdaptiveQuality({ initial: "medium" });
    quality.sample(48, 0);
    quality.sample(48, 4000);
    expect(quality.getTier()).toBe("medium");
    expect(quality.sample(48, 8000).steppedDown).toBe(false);
    expect(quality.sample(48, 8000).steppedUp).toBe(false);
  });

  it("honors a manual quality override and ignores FPS until cleared", () => {
    const quality = createAdaptiveQuality({ initial: "high" });
    quality.setOverride("low");
    quality.sample(12, 0);
    quality.sample(12, 4000);
    expect(quality.getTier()).toBe("low");
    quality.setOverride(null);
    quality.sample(60, 4100);
    quality.sample(60, 7100);
    expect(quality.getTier()).toBe("medium");
  });

  it("backs off after a failed quality upgrade instead of oscillating", () => {
    const quality = createAdaptiveQuality({ initial: "medium" });
    quality.sample(60, 0);
    expect(quality.sample(60, 3000).tier).toBe("high");
    quality.sample(30, 3100);
    expect(quality.sample(30, 6100).tier).toBe("medium");
    quality.sample(60, 6200);
    expect(quality.sample(60, 9200).steppedUp).toBe(false);
    expect(quality.getTier()).toBe("medium");
    expect(quality.sample(60, 12_200).tier).toBe("high");
  });

  it("emits renderer.quality_stepped_down with the required structured fields", async () => {
    const fetchMock = vi.fn().mockResolvedValue({ ok: true, status: 202 });
    vi.stubGlobal("fetch", fetchMock);
    vi.stubGlobal("navigator", { userAgent: "Mozilla/5.0 Chrome/120.0.0.0" });

    const quality = createAdaptiveQuality({
      initial: "high",
      cityId: "cty_bench",
    });
    quality.sample(28, 0, { drawCalls: 12, fpsAvg: 28 });
    await quality.sampleAndLog(28, 3000, { drawCalls: 12, fpsAvg: 28 });

    expect(fetchMock).toHaveBeenCalled();
    const bodies = fetchMock.mock.calls.map((call) => {
      const init = call[1] as RequestInit;
      return JSON.parse(typeof init.body === "string" ? init.body : "{}") as Record<
        string,
        unknown
      >;
    });
    const stepped = bodies.find((body) => body.event === "renderer.quality_stepped_down");
    expect(stepped).toBeDefined();
    expect(stepped?.renderer).toBe("webgl2");
    expect(stepped?.browser).toBe("chromium");
    expect(stepped?.fps_avg).toBe(28);
    expect(stepped?.draw_calls).toBe(12);
    expect(stepped?.shadow_map_size).toBe(1024);
    expect(stepped?.quality_tier).toBe("medium");
    expect(stepped?.city_id).toBe("cty_bench");
    expect(typeof stepped?.session_id).toBe("string");
  });
});
