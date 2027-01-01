import { describe, expect, it } from "vitest";
import { DRIVE_MS, type Truck } from "../../state/crewController";
import { buildCitySceneModel } from "./sceneModel";
import { createFleet, overflowBadges, truckColor, truckGeometry } from "./truckFleet";

const model = buildCitySceneModel({
  cityId: "c",
  districts: [{ id: "d1", bounds: { x: 0, z: 0, w: 10, d: 10 } }],
  buildings: [
    { id: "a", districtId: "d1", language: "go", tier: "house", pos: { x: 2, z: 2 } },
    { id: "b", districtId: "d1", language: "go", tier: "house", pos: { x: 7, z: 7 } },
  ],
});

const parked = (session: string, slot: number): Truck => ({
  session,
  from: null,
  fromSlot: 0,
  to: "a",
  slot,
  progress: 1,
});

describe("truck fleet", () => {
  it("parks three trucks at the curb and badges the rest", () => {
    const trucks = ["s1", "s2", "s3", "s4", "s5"].map(parked);
    expect(createFleet(model).frame(trucks, 16)).toHaveLength(3);
    expect(overflowBadges(model, trucks)).toMatchObject([{ buildingId: "a", count: 2 }]);
    expect(overflowBadges(model, trucks.slice(0, 3))).toEqual([]);
  });

  it("still shows an overflow truck while it drives", () => {
    const truck = { ...parked("s4", 3), progress: 0.5 };
    expect(createFleet(model).frame([truck], 16)).toHaveLength(1);
    expect(overflowBadges(model, [truck])).toEqual([]);
  });

  it("glides between controller ticks without running ahead", () => {
    const fleet = createFleet(model);
    const truck = { ...parked("s1", 0), progress: 0.25 };
    const at = (dtMs: number) => {
      const [pose] = fleet.frame([truck], dtMs);
      return { x: pose?.x, z: pose?.z };
    };
    const start = at(0);
    const next = at(16);
    expect(next).not.toEqual(start);
    const limit = at(DRIVE_MS);
    expect(at(DRIVE_MS)).toEqual(limit);
    const [ahead] = createFleet(model).frame([{ ...truck, progress: 0.25 + 60 / DRIVE_MS }], 0);
    expect(limit.x).toBeCloseTo(ahead?.x ?? 0);
    expect(limit.z).toBeCloseTo(ahead?.z ?? 0);
  });

  it("starts over when a truck begins a new leg", () => {
    const fleet = createFleet(model);
    fleet.frame([{ ...parked("s1", 0), progress: 0.9 }], 16);
    const leg = { session: "s1", from: "a", fromSlot: 0, to: "b", slot: 0, progress: 0 };
    const [pose] = fleet.frame([leg], 0);
    const [fresh] = createFleet(model).frame([leg], 0);
    expect(pose).toEqual(fresh);
  });

  it("skips trucks headed to buildings the scene does not have", () => {
    expect(createFleet(model).frame([{ ...parked("s1", 0), to: "gone" }], 16)).toEqual([]);
  });

  it("gives a session the same livery every time, never traffic amber", () => {
    const colors = Array.from({ length: 40 }, (_, i) => truckColor(`session-${String(i)}`));
    expect(truckColor("session-1")).toBe(colors[1]);
    expect(new Set(colors).size).toBeGreaterThan(3);
    expect(colors).not.toContain("#f59e0b");
  });

  it("bakes face shading so the livery stays bright without scene lights", () => {
    const geometry = truckGeometry();
    const color = geometry.getAttribute("color");
    const normal = geometry.getAttribute("normal");
    const liveryTops: number[] = [];
    const liverySides: number[] = [];
    for (let i = 0; i < color.count; i++) {
      const white = color.getX(i) === color.getY(i) && color.getY(i) === color.getZ(i);
      if (!white) continue;
      if (normal.getY(i) > 0.9) liveryTops.push(color.getX(i));
      else if (Math.abs(normal.getZ(i)) > 0.9) liverySides.push(color.getX(i));
    }
    expect(Math.max(...liveryTops)).toBe(1);
    expect(Math.max(...liverySides)).toBeLessThan(1);
    expect(Math.min(...liverySides)).toBeGreaterThan(0.4);
  });

  it("builds a truck longer than an ambient car as one vertex-coloured mesh", () => {
    const geometry = truckGeometry();
    geometry.computeBoundingBox();
    const box = geometry.boundingBox;
    expect((box?.max.x ?? 0) - (box?.min.x ?? 0)).toBeGreaterThan(1.8);
    expect(box?.min.y).toBeGreaterThanOrEqual(0);
    expect(geometry.getAttribute("color").count).toBe(geometry.getAttribute("position").count);
  });
});
