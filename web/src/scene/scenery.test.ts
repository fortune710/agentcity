import { describe, expect, it } from "vitest";
import { lotScenery, outerWater } from "./scenery";

describe("scenery", () => {
  it("maps spare/empty lots deterministically from cityId + lotCoord", () => {
    const a = lotScenery("cty_1", { x: 4, z: 8 }, false);
    const b = lotScenery("cty_1", { x: 4, z: 8 }, false);
    expect(a).toBe(b);
    const empty = lotScenery("cty_1", { x: 4, z: 8 }, true);
    expect(["cleared", "park"]).toContain(empty);
  });

  it("generates outer water planes", () => {
    const water = outerWater([
      { x: 0, z: 0, w: 10, d: 10 },
      { x: 20, z: 0, w: 10, d: 10 },
    ]);
    expect(water.length).toBe(3);
  });
});
