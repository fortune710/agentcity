import { describe, expect, it } from "vitest";
import { buildRoadGraph } from "../roadGraph";
import { seedTraffic } from "../ambientTraffic";
import { createTrafficUpdater } from "./trafficUpdater";

describe("trafficUpdater", () => {
  const graph = buildRoadGraph(
    [
      { id: "dst_a", x: 0, z: 0, w: 20, d: 16 },
      { id: "dst_b", x: 30, z: 0, w: 20, d: 16 },
    ],
    2,
  );
  const edgeIds = graph.edges.map((e) => e.id);

  it("advances cars deterministically along lanes", () => {
    const cars = seedTraffic(edgeIds, 40, 7);
    const a = createTrafficUpdater(graph, cars);
    const b = createTrafficUpdater(graph, seedTraffic(edgeIds, 40, 7));
    a.step(0.5);
    b.step(0.5);
    expect(Array.from(a.matrices)).toEqual(Array.from(b.matrices));
    expect(a.cars.map((c) => c.t)).toEqual(b.cars.map((c) => c.t));
    const before = a.cars[0]?.t ?? 0;
    a.step(0.25);
    expect(a.cars[0]?.t).not.toBe(before);
  });

  it("keeps headway spacing between cars on the same edge", () => {
    const updater = createTrafficUpdater(graph, [
      { edgeId: edgeIds[0] ?? "dst_a_e0", t: 0.1, speed: 0.4 },
      { edgeId: edgeIds[0] ?? "dst_a_e0", t: 0.12, speed: 0.05 },
    ]);
    updater.step(0.2);
    const first = updater.cars[0];
    const second = updater.cars[1];
    expect(first).toBeDefined();
    expect(second).toBeDefined();
    if (!first || !second) return;
    const gap = Math.abs(first.t - second.t);
    expect(Math.min(gap, 1 - gap)).toBeGreaterThanOrEqual(0.04);
  });

  it("writes instance matrices in place with zero per-frame allocations", () => {
    const cars = seedTraffic(edgeIds, 80, 3);
    const updater = createTrafficUpdater(graph, cars);
    const buffer = updater.matrices;
    const carsRef = updater.cars;
    updater.step(0.016);
    updater.step(0.016);
    expect(updater.matrices).toBe(buffer);
    expect(updater.cars).toBe(carsRef);
    expect(buffer).toBeInstanceOf(Float32Array);
    expect(buffer.length).toBe(cars.length * 16);
    const moved = buffer[12] !== 0 || buffer[14] !== 0;
    expect(moved).toBe(true);
  });
});
