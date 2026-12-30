import { describe, expect, it } from "vitest";
import { seedTraffic, trafficDensity } from "./ambientTraffic";

describe("ambientTraffic", () => {
  it("follows a capped logarithmic density curve", () => {
    expect(trafficDensity(50)).toBeLessThan(trafficDensity(5000));
    expect(trafficDensity(5000)).toBeLessThanOrEqual(80);
    expect(trafficDensity(0)).toBe(0);
  });

  it("seeds deterministic cars", () => {
    const edges = ["e1", "e2", "e3"];
    const cars = seedTraffic(edges, 100, 42);
    expect(cars).toHaveLength(24);
    for (const car of cars) {
      expect(edges).toContain(car.edgeId);
      expect(car.t).toBeGreaterThanOrEqual(0);
      expect(car.t).toBeLessThan(1);
      expect(car.speed).toBeGreaterThanOrEqual(0.05);
      expect(car.speed).toBeLessThanOrEqual(0.099);
    }
    expect(cars).toEqual(seedTraffic(edges, 100, 42));
  });
});
