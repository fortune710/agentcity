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
    expect(model.buildings[0]?.x).toBe(0);
    expect(model.districts.length).toBeGreaterThan(0);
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
