import { describe, expect, it } from "vitest";
import { aabbVisible, benchmarkCountFromQuery, qualityFromQuery } from "./perfBudget";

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
  });
});
