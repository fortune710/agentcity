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
    expect(seedTraffic(edges, 100, 42)).toEqual(seedTraffic(edges, 100, 42));
  });
});
