import { afterEach, describe, expect, it, vi } from "vitest";
import { buildCitySceneModel } from "./sceneModel";
import {
  createBenchmarkSnapshot,
  sampleBenchmark,
  validateBenchmarkFixture,
} from "./benchmarkFixture";
import { BENCHMARK_BUILDING_COUNT, MAX_DRAW_CALLS } from "./perfBudget";
import { resetClientLogger } from "../../state/clientLogger";

describe("benchmarkFixture", () => {
  afterEach(() => {
    resetClientLogger();
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
  });

  it("builds a valid 5,000-building city fixture", () => {
    const snapshot = createBenchmarkSnapshot();
    const result = validateBenchmarkFixture(snapshot);
    expect(result.ok).toBe(true);
    expect(result.buildingCount).toBe(BENCHMARK_BUILDING_COUNT);
    expect(result.errors).toEqual([]);
    expect(snapshot.buildings).toHaveLength(5000);
    const ids = new Set(snapshot.buildings.map((b) => b.id));
    expect(ids.size).toBe(5000);
    expect(snapshot.districts?.length).toBeGreaterThan(1);
    expect(snapshot.cityId).toBe("cty_bench_5000");
  });

  it("rejects fixtures that are short, duplicated, or missing layout", () => {
    const snapshot = createBenchmarkSnapshot(10);
    const first = snapshot.buildings[0];
    if (!first) throw new Error("expected fixture building");
    snapshot.buildings[1] = { ...first };
    const result = validateBenchmarkFixture(snapshot, 10);
    expect(result.ok).toBe(false);
    expect(result.errors.length).toBeGreaterThan(0);

    const missing = validateBenchmarkFixture({ buildings: [] }, 5000);
    expect(missing.ok).toBe(false);
  });

  it("produces a scene model whose instanced draw estimate stays within budget", () => {
    const model = buildCitySceneModel(createBenchmarkSnapshot());
    expect(model.buildings).toHaveLength(5000);
    expect(model.roads.edges.length).toBeGreaterThan(0);
    const sample = sampleBenchmark({
      fpsAvg: 48,
      drawCalls: 11,
      shadowMapSize: 1024,
      qualityTier: "medium",
      durationMs: 1200,
      cityId: model.cityId,
    });
    expect(sample.drawCalls).toBeLessThanOrEqual(MAX_DRAW_CALLS);
    expect(sample.withinBudget).toBe(true);
    expect(sample.meetsFpsTarget).toBe(true);
  });

  it("emits renderer.benchmark_sampled with the required structured fields", async () => {
    const fetchMock = vi.fn().mockResolvedValue({ ok: true, status: 202 });
    vi.stubGlobal("fetch", fetchMock);
    vi.stubGlobal("navigator", { userAgent: "Mozilla/5.0 Chrome/120.0.0.0" });

    const sample = sampleBenchmark({
      fpsAvg: 46.5,
      drawCalls: 14,
      shadowMapSize: 2048,
      qualityTier: "high",
      durationMs: 2000,
      cityId: "cty_bench_5000",
    });
    await sample.log();

    expect(fetchMock).toHaveBeenCalledTimes(1);
    const init = fetchMock.mock.calls[0]?.[1] as RequestInit;
    const body = JSON.parse(typeof init.body === "string" ? init.body : "{}") as Record<
      string,
      unknown
    >;
    expect(body.event).toBe("renderer.benchmark_sampled");
    expect(body.renderer).toBe("webgl2");
    expect(body.browser).toBe("chromium");
    expect(body.fps_avg).toBe(46.5);
    expect(body.draw_calls).toBe(14);
    expect(body.shadow_map_size).toBe(2048);
    expect(body.quality_tier).toBe("high");
    expect(body.city_id).toBe("cty_bench_5000");
    expect(typeof body.session_id).toBe("string");
  });
});
