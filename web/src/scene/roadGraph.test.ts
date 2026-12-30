import { describe, expect, it } from "vitest";
import { buildRoadGraph, findPath } from "./roadGraph";

describe("roadGraph", () => {
  const districts = [
    { id: "dst_a", x: 0, z: 0, w: 20, d: 16 },
    { id: "dst_b", x: 30, z: 0, w: 20, d: 16 },
  ];

  it("builds deterministic nodes/edges", () => {
    const a = buildRoadGraph(districts, 2);
    const b = buildRoadGraph(districts, 2);
    expect(a).toEqual(b);
    expect(a.nodes.length).toBeGreaterThan(0);
    expect(a.edges.length).toBeGreaterThan(0);
  });

  it("finds a valid A* route between districts", () => {
    const g = buildRoadGraph(districts, 2);
    const path = findPath(g, "dst_a_c0", "dst_b_c2");
    expect(path).not.toBeNull();
    expect(path![0]).toBe("dst_a_c0");
    expect(path![path!.length - 1]).toBe("dst_b_c2");
  });
});
