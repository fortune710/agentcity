import { describe, expect, it } from "vitest";
import { craneLayout, growthScales, scaleParts } from "./construction";
import { buildCitySceneModel } from "./sceneModel";

const model = buildCitySceneModel({
  cityId: "c",
  buildings: [
    { id: "a", language: "go", tier: "house", loc: 60, pos: { x: 0, z: 0 } },
    { id: "b", language: "go", tier: "house", loc: 60, pos: { x: 4, z: 0 } },
  ],
});
const small = { loc: 10, tier: "house" };
const big = { loc: 60, tier: "house" };

describe("construction geometry", () => {
  it("scales a growing building from its old height to its new one", () => {
    const at = (progress: number) =>
      growthScales(model.buildings, { a: { from: small, to: big, progress } });
    const start = at(0).a ?? 0;
    expect(start).toBeGreaterThan(0);
    expect(start).toBeLessThan(1);
    expect(at(0.5).a).toBeCloseTo((start + 1) / 2);
    expect(at(1).a).toBeCloseTo(1);
    expect(at(0).b).toBeUndefined();
  });

  it("keeps parts on the ground while adding floors", () => {
    const parts = [
      { buildingId: "a", y: 2, sy: 4, floors: 4 },
      { buildingId: "b", y: 2, sy: 4, floors: 4 },
    ];
    expect(scaleParts(parts, { a: 0.5 })).toEqual([
      { buildingId: "a", y: 1, sy: 2, floors: 2 },
      parts[1],
    ]);
  });

  it("leaves the parts array untouched when nothing is growing", () => {
    const parts = [{ buildingId: "a", y: 2, sy: 4, floors: 4 }];
    expect(scaleParts(parts, {})).toBe(parts);
  });

  it("stands a crane beside each building, rising with its level", () => {
    const building = model.buildings[0];
    if (!building) throw new Error("fixture has no building");
    const half = craneLayout(building, 0.5);
    const full = craneLayout(building, 1);
    expect(full.mast.x).toBeGreaterThan(building.x + building.w / 2);
    expect(full.mast.height).toBeGreaterThan(building.height);
    expect(half.mast.height).toBeCloseTo(full.mast.height / 2);
    expect(full.jib.y).toBeCloseTo(full.mast.height);
  });
});
