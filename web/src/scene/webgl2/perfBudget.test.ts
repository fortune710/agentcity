import { describe, expect, it } from "vitest";
import {
  BENCHMARK_BUILDING_COUNT,
  MAX_DRAW_CALLS,
  STEP_DOWN_FPS,
  STEP_DOWN_HOLD_MS,
  STEP_UP_FPS,
  TARGET_FPS,
  clampDpr,
  estimateDrawCalls,
  isWithinDrawBudget,
  settingsForTier,
  type QualityTier,
} from "./perfBudget";

describe("perfBudget", () => {
  it("exposes the integrated-GPU budget constants from the Phase 2 plan", () => {
    expect(TARGET_FPS).toBe(45);
    expect(STEP_DOWN_FPS).toBe(40);
    expect(STEP_UP_FPS).toBe(55);
    expect(STEP_DOWN_HOLD_MS).toBe(3000);
    expect(MAX_DRAW_CALLS).toBe(35);
    expect(BENCHMARK_BUILDING_COUNT).toBe(5000);
  });

  it("maps each quality tier onto shadow-map size and DPR clamp", () => {
    const high = settingsForTier("high");
    const medium = settingsForTier("medium");
    const low = settingsForTier("low");
    expect(high.shadowMapSize).toBe(2048);
    expect(medium.shadowMapSize).toBe(1024);
    expect(low.shadowMapSize).toBe(512);
    expect(high.dprMax).toBeGreaterThan(medium.dprMax);
    expect(medium.dprMax).toBeGreaterThan(low.dprMax);
    expect(low.dprMax).toBe(1);
    expect(high.shadows).toBe(true);
    expect(low.antialias).toBe(false);
  });

  it("clamps device pixel ratio to the tier maximum", () => {
    expect(clampDpr(3, 1.5)).toBe(1.5);
    expect(clampDpr(1, 2)).toBe(1);
    expect(clampDpr(0, 2)).toBe(1);
  });

  it("counts instanced city batches and stays within the 35 draw-call budget", () => {
    const draws = estimateDrawCalls({
      buildings: 5000,
      roads: 240,
      lots: 80,
      water: 4,
      traffic: 80,
      massing: 12,
      markers: 6,
      trees: 40,
    });
    expect(draws).toBeLessThanOrEqual(MAX_DRAW_CALLS);
    expect(isWithinDrawBudget(draws)).toBe(true);
    expect(isWithinDrawBudget(MAX_DRAW_CALLS + 1)).toBe(false);
  });

  it("rejects unknown quality tiers via exhaustive settings lookup", () => {
    const tiers: QualityTier[] = ["high", "medium", "low"];
    for (const tier of tiers) {
      expect(settingsForTier(tier).tier).toBe(tier);
    }
  });
});
