import { describe, expect, it } from "vitest";
import { lampPosition, rigBoxes, type RigBox } from "./rigs";
import { buildCitySceneModel, type SceneBuilding } from "./sceneModel";

const model = buildCitySceneModel({
  cityId: "c",
  buildings: ["house", "midrise", "tower", "supertall"].map((tier, index) => ({
    id: tier,
    language: "go",
    tier,
    loc: tier === "supertall" ? 2000 : 300,
    pos: { x: index * 6, z: 0 },
  })),
});

function building(tier: string): SceneBuilding {
  const found = model.buildings.find((candidate) => candidate.id === tier);
  if (!found) throw new Error(`fixture has no ${tier}`);
  return found;
}

const top = (boxes: RigBox[]) => Math.max(...boxes.map((box) => box.y + box.sy / 2));
const colorsOf = (boxes: RigBox[]) => new Set(boxes.map((box) => box.color));
const poles = (boxes: RigBox[], height: number) => boxes.filter((box) => box.sy > height * 0.9);

describe("height-tiered crews", () => {
  it("puts a ground crew in front of a house", () => {
    const house = building("house");
    const boxes = rigBoxes(house, 1, []);
    expect(top(boxes)).toBeLessThan(1.2);
    expect(boxes.every((box) => box.z > house.z + house.d || box.x > house.x + house.w)).toBe(true);
  });

  it("wraps a mid-rise in scaffolding up to its roof", () => {
    const midrise = building("midrise");
    const boxes = rigBoxes(midrise, 1, []);
    expect(poles(boxes, midrise.height)).toHaveLength(4);
    expect(top(boxes)).toBeGreaterThan(midrise.height * 0.9);
    expect(top(boxes)).toBeLessThan(midrise.height + 1);
  });

  it.each(["tower", "supertall"])("raises a climbing crane above a %s", (tier) => {
    const tall = building(tier);
    const boxes = rigBoxes(tall, 1, []);
    expect(top(boxes)).toBeGreaterThan(tall.height + 2);
    expect(poles(boxes, tall.height)).toHaveLength(1);
  });

  it.each(["house", "midrise", "tower"])("deploys the %s rig with its level", (tier) => {
    const target = building(tier);
    expect(top(rigBoxes(target, 0.5, []))).toBeLessThan(top(rigBoxes(target, 1, [])));
    expect(rigBoxes(target, 0, [])).toEqual([]);
  });

  it.each(["house", "midrise", "tower"])(
    "marks the shared %s rig with every session's colour",
    (tier) => {
      const colors = ["#ff0000", "#00ff00", "#0000ff"];
      const shared = colorsOf(rigBoxes(building(tier), 1, colors));
      for (const color of colors) expect(shared).toContain(color);
      expect(colorsOf(rigBoxes(building(tier), 1, ["#ff0000"]))).not.toContain("#00ff00");
    },
  );

  it("hangs the test lamp over the middle of the roof", () => {
    const tower = building("tower");
    const lamp = lampPosition(tower);
    expect(lamp.x).toBeCloseTo(tower.x + tower.w / 2);
    expect(lamp.z).toBeCloseTo(tower.z + tower.d / 2);
    expect(lamp.y).toBeGreaterThan(tower.height);
  });
});
