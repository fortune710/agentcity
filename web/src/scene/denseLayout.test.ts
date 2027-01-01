import { describe, expect, it } from "vitest";
import {
  densifyDistrictBounds,
  isTighterThan,
  relocateBuildingsToDenseDistricts,
  sidewalksForDistricts,
} from "./denseLayout";

describe("denseLayout", () => {
  it("shrinks oversized districts to hug building footprints", () => {
    const districts = [
      { id: "dst_a", x: 0, z: 0, w: 40, d: 30 },
      { id: "dst_b", x: 50, z: 0, w: 40, d: 30 },
    ];
    const buildings = [
      { districtId: "dst_a", x: 2, z: 2, w: 2, d: 2 },
      { districtId: "dst_a", x: 5, z: 2, w: 2, d: 2 },
      { districtId: "dst_b", x: 52, z: 3, w: 3, d: 3 },
    ];
    const dense = densifyDistrictBounds(districts, buildings);
    expect(dense).toHaveLength(2);
    const a = dense[0];
    const b = dense[1];
    const source = districts[0];
    expect(a).toBeDefined();
    expect(b).toBeDefined();
    expect(source).toBeDefined();
    if (!a || !b || !source) return;
    expect(isTighterThan(source, a)).toBe(true);
    expect(a.w).toBeLessThan(20);
    expect(a.d).toBeLessThan(20);
    // Two districts pack into adjacent cells of a 2-column grid.
    expect(b.x).toBeGreaterThanOrEqual(a.w);
  });

  it("relocates buildings into densified district origins", () => {
    const before = [{ id: "dst_a", x: 10, z: 5, w: 24, d: 20 }];
    const buildings = [{ districtId: "dst_a", x: 12, z: 7, w: 2, d: 2 }];
    const after = densifyDistrictBounds(before, buildings);
    const moved = relocateBuildingsToDenseDistricts(buildings, before, after);
    const src = buildings[0];
    const prev = before[0];
    const next = after[0];
    expect(src).toBeDefined();
    expect(prev).toBeDefined();
    expect(next).toBeDefined();
    if (!src || !prev || !next) return;
    expect(moved[0]?.x).toBeCloseTo(src.x - prev.x + next.x);
  });

  it("does not let one very wide district set the size of every grid cell", () => {
    const ids = Array.from({ length: 124 }, (_, i) => `dst_${String(i).padStart(3, "0")}`);
    const districts = ids.map((id, i) => ({ id, x: i * 13, z: 0, w: 10, d: 7 }));
    // The first folder is a 600-unit strip, as long-row city.json files can hold.
    const buildings = districts.flatMap((d, i) => [
      { districtId: d.id, x: d.x + 1.5, z: 1.5, w: 2, d: 2 },
      { districtId: d.id, x: d.x + (i === 0 ? 600 : 4.1), z: 1.5, w: 2, d: 2 },
    ]);
    const dense = densifyDistrictBounds(districts, buildings);
    const width = Math.max(...dense.map((d) => d.x + d.w));
    const depth = Math.max(...dense.map((d) => d.z + d.d));
    expect(width).toBeLessThan(650);
    expect(depth).toBeLessThan(200);
  });

  it("keeps same-sized districts on a square grid", () => {
    const districts = Array.from({ length: 9 }, (_, i) => ({
      id: `dst_${String(i)}`,
      x: i * 13,
      z: 0,
      w: 10,
      d: 7,
    }));
    const dense = densifyDistrictBounds(districts, []);
    expect(new Set(dense.map((d) => d.x)).size).toBe(3);
    expect(new Set(dense.map((d) => d.z)).size).toBe(3);
  });

  it("emits four sidewalk segments per district", () => {
    const sidewalks = sidewalksForDistricts([{ id: "dst_a", x: 0, z: 0, w: 10, d: 8 }]);
    expect(sidewalks).toHaveLength(4);
    expect(sidewalks.every((s) => s.w > 0 && s.d > 0)).toBe(true);
  });
});
