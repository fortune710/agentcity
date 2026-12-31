import { describe, expect, it } from "vitest";
import { buildCitySceneModel } from "./sceneModel";

describe("sceneModel", () => {
  it("falls back to a deterministic grid when snapshot layout is missing", () => {
    const model = buildCitySceneModel({
      buildings: [
        { id: "b_a", language: "go", tier: "house", loc: 12 },
        { id: "b_b", language: "ts", tier: "midrise", loc: 200 },
      ],
    });
    expect(model.buildings).toHaveLength(2);
    const first = model.buildings[0];
    const second = model.buildings[1];
    const district = model.districts[0];
    expect(first).toBeDefined();
    expect(second).toBeDefined();
    expect(district).toBeDefined();
    if (!first || !second || !district) return;
    // Densify shifts lots into a tight block; preserve relative spacing.
    expect(second.x - first.x).toBe(4);
    expect(district.w).toBeLessThan(20);
    expect(model.sidewalks.length).toBeGreaterThan(0);
    expect(model.roads.edges.length).toBeGreaterThan(0);
  });

  it("places empty lots as scenery", () => {
    const model = buildCitySceneModel({
      cityId: "cty_x",
      buildings: [
        {
          id: "b_empty",
          language: "go",
          tier: "house",
          lotStatus: "empty",
          pos: { x: 4, z: 4 },
        },
      ],
    });
    expect(model.buildings).toHaveLength(0);
    expect(model.lots[0]?.empty).toBe(true);
  });
});
