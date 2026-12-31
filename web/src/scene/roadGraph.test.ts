import { describe, expect, it } from "vitest";
import { buildRoadGraph, findPath, type DistrictBounds, type RoadGraph } from "./roadGraph";

function districtOf(nodeId: string) {
  return nodeId.replace(/_c\d+$/, "");
}

function connectorEdges(graph: RoadGraph) {
  return graph.edges.filter((e) => districtOf(e.from) !== districtOf(e.to));
}

function nodePos(graph: RoadGraph, id: string) {
  const node = graph.nodes.find((n) => n.id === id);
  expect(node).toBeDefined();
  if (!node) throw new Error(`missing node ${id}`);
  return node.pos;
}

function midpointInside(district: DistrictBounds, ax: number, az: number, bx: number, bz: number) {
  const mx = (ax + bx) / 2;
  const mz = (az + bz) / 2;
  return (
    mx > district.x &&
    mx < district.x + district.w &&
    mz > district.z &&
    mz < district.z + district.d
  );
}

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
    if (!path) throw new Error("expected path");
    expect(path[0]).toBe("dst_a_c0");
    expect(path[path.length - 1]).toBe("dst_b_c2");
  });

  it("connects districts beyond the nearby-distance cutoff", () => {
    const far = [
      { id: "dst_a", x: 0, z: 0, w: 24, d: 20 },
      { id: "dst_b", x: 100, z: 0, w: 24, d: 20 },
    ];
    const g = buildRoadGraph(far, 2);
    const path = findPath(g, "dst_a_c0", "dst_b_c2");
    expect(path).not.toBeNull();
    if (!path) throw new Error("expected path");
    expect(path[0]).toBe("dst_a_c0");
    expect(path[path.length - 1]).toBe("dst_b_c2");
  });

  it("joins facing corners when district ID order disagrees with x order", () => {
    const reversed = [
      { id: "dst_b", x: 0, z: 0, w: 24, d: 20 },
      { id: "dst_a", x: 30, z: 0, w: 24, d: 20 },
    ];
    const g = buildRoadGraph(reversed, 2);
    const connectors = connectorEdges(g);
    expect(connectors.length).toBeGreaterThan(0);
    const facing = new Set([
      "dst_a_c0|dst_b_c1",
      "dst_a_c3|dst_b_c2",
      "dst_b_c1|dst_a_c0",
      "dst_b_c2|dst_a_c3",
    ]);
    for (const edge of connectors) {
      expect(facing.has(`${edge.from}|${edge.to}`)).toBe(true);
      const a = nodePos(g, edge.from);
      const b = nodePos(g, edge.to);
      expect(Math.hypot(a.x - b.x, a.z - b.z)).toBeLessThan(10);
    }
    expect(findPath(g, "dst_a_c0", "dst_b_c2")).not.toBeNull();
  });

  it("joins facing corners for stacked districts without crossing interiors", () => {
    const stacked = [
      { id: "dst_a", x: 0, z: 0, w: 24, d: 20 },
      { id: "dst_b", x: 0, z: 30, w: 24, d: 20 },
    ];
    const g = buildRoadGraph(stacked, 2);
    const connectors = connectorEdges(g);
    expect(connectors.length).toBeGreaterThan(0);
    const facing = new Set([
      "dst_a_c2|dst_b_c1",
      "dst_a_c3|dst_b_c0",
      "dst_b_c1|dst_a_c2",
      "dst_b_c0|dst_a_c3",
    ]);
    for (const edge of connectors) {
      expect(facing.has(`${edge.from}|${edge.to}`)).toBe(true);
      const a = nodePos(g, edge.from);
      const b = nodePos(g, edge.to);
      for (const d of stacked) {
        expect(midpointInside(d, a.x, a.z, b.x, b.z)).toBe(false);
      }
    }
    expect(findPath(g, "dst_a_c0", "dst_b_c2")).not.toBeNull();
  });
});
