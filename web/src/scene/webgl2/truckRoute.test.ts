import { describe, expect, it } from "vitest";
import { buildCitySceneModel } from "./sceneModel";
import { pointAlong, truckPose, truckRoute } from "./truckRoute";

const model = buildCitySceneModel({
  cityId: "c",
  districts: [
    { id: "d1", bounds: { x: 0, z: 0, w: 10, d: 10 } },
    { id: "d2", bounds: { x: 20, z: 0, w: 10, d: 10 } },
  ],
  buildings: [
    { id: "a", districtId: "d1", language: "go", tier: "house", pos: { x: 2, z: 2 } },
    { id: "b", districtId: "d2", language: "go", tier: "house", pos: { x: 22, z: 2 } },
  ],
});

interface Point {
  x: number;
  z: number;
}

function onARoad({ x, z }: Point): boolean {
  const nodes = new Map(model.roads.nodes.map((n) => [n.id, n.pos]));
  return model.roads.edges.some((edge) => {
    const from = nodes.get(edge.from);
    const to = nodes.get(edge.to);
    if (!from || !to) return false;
    const length = Math.hypot(to.x - from.x, to.z - from.z);
    const detour = Math.hypot(x - from.x, z - from.z) + Math.hypot(x - to.x, z - to.z) - length;
    return detour < 1e-6;
  });
}

function midpoints(route: Point[]): Point[] {
  return route.slice(1).map((point, i) => {
    const previous = route[i] ?? point;
    return { x: (point.x + previous.x) / 2, z: (point.z + previous.z) / 2 };
  });
}

describe("truck routes", () => {
  it("follows roads from one building's curb to another's", () => {
    const route = truckRoute(model, { buildingId: "a", slot: 0 }, { buildingId: "b", slot: 0 });
    expect(route?.length).toBeGreaterThan(2);
    for (const point of [...(route ?? []), ...midpoints(route ?? [])]) {
      expect(onARoad(point)).toBe(true);
    }
  });

  it("starts and ends at the same depot", () => {
    const stop = { buildingId: "b", slot: 0 };
    const arriving = truckRoute(model, null, stop);
    const leaving = truckRoute(model, stop, null);
    expect(arriving?.[0]).toEqual(leaving?.at(-1));
    expect(arriving?.at(-1)).toEqual(leaving?.[0]);
  });

  it("parks trucks in different slots apart from each other", () => {
    const end = (slot: number) =>
      truckRoute(model, null, { buildingId: "a", slot })?.at(-1) ?? { x: 0, z: 0 };
    const [first, second] = [end(0), end(1)];
    expect(Math.hypot(first.x - second.x, first.z - second.z)).toBeGreaterThan(2.7);
    expect(onARoad(second)).toBe(true);
  });

  it("has no route to a building that is not in the city", () => {
    expect(truckRoute(model, null, { buildingId: "gone", slot: 0 })).toBeNull();
  });

  it("pulls a parked truck over to the building's side of the road", () => {
    const stop = { buildingId: "a", slot: 0 };
    const centre = truckRoute(model, null, stop)?.at(-1) ?? { x: 0, z: 0 };
    const pose = truckPose(model, { from: null, fromSlot: 0, to: "a", slot: 0, progress: 1 });
    const building = model.buildings.find((b) => b.id === "a");
    const home = { x: (building?.x ?? 0) + 1, z: (building?.z ?? 0) + 1 };
    const distance = (p: Point) => Math.hypot(p.x - home.x, p.z - home.z);
    expect(distance(pose ?? centre)).toBeLessThan(distance(centre));
    expect(Math.hypot((pose?.x ?? 0) - centre.x, (pose?.z ?? 0) - centre.z)).toBeLessThan(0.7);
  });

  it("walks a route by distance and reports the heading", () => {
    const route = [
      { x: 0, z: 0 },
      { x: 4, z: 0 },
      { x: 4, z: 12 },
    ];
    expect(pointAlong(route, 0.125)).toMatchObject({ x: 2, z: 0, heading: 0 });
    const turned = pointAlong(route, 0.625);
    expect(turned).toMatchObject({ x: 4, z: 6 });
    expect(turned.heading).toBeCloseTo(-Math.PI / 2);
    expect(pointAlong(route, 1)).toMatchObject({ x: 4, z: 12 });
  });
});
