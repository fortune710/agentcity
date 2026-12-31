import { describe, expect, it } from "vitest";
import {
  aabbVisible,
  benchmarkCountFromQuery,
  cameraFraming,
  qualityFromQuery,
  shouldUseCityDistrictLOD,
} from "./perfBudget";

describe("perfBudget helpers", () => {
  it("keeps overlapping AABBs and culls boxes outside the view", () => {
    const view = { minX: 0, minZ: 0, maxX: 10, maxZ: 10 };
    expect(aabbVisible({ minX: 2, minZ: 2, maxX: 4, maxZ: 4 }, view)).toBe(true);
    expect(aabbVisible({ minX: 20, minZ: 20, maxX: 22, maxZ: 22 }, view)).toBe(false);
  });

  it("parses quality and benchmark query overrides", () => {
    expect(qualityFromQuery("?renderer=webgl2&quality=low")).toBe("low");
    expect(qualityFromQuery("?quality=auto")).toBeNull();
    expect(benchmarkCountFromQuery("?benchmark=1")).toBe(5000);
    expect(benchmarkCountFromQuery("?benchmark=5000")).toBe(5000);
    expect(benchmarkCountFromQuery("")).toBeNull();
    expect(benchmarkCountFromQuery("?benchmark=0.5")).toBeNull();
    expect(benchmarkCountFromQuery("?benchmark=1e100")).toBeNull();
    expect(benchmarkCountFromQuery("?benchmark=10001")).toBeNull();
    expect(benchmarkCountFromQuery("?benchmark=10000")).toBe(10000);
  });

  it("reframes the camera from the live city extent", () => {
    const framing = cameraFraming({ cx: 80, cz: 40, span: 100 }, 120);
    expect(framing.lookAt[0]).toBe(80);
    expect(framing.lookAt[2]).toBe(40);
    expect(framing.position[0]).toBeGreaterThan(80);
    expect(framing.zoom).toBeGreaterThan(5);
  });

  it("keeps buildings visible at the fitted camera distance", () => {
    expect(shouldUseCityDistrictLOD(140, 140)).toBe(false);
    expect(shouldUseCityDistrictLOD(250, 140)).toBe(true);
  });
});
