/** Ambient traffic density on a capped logarithmic curve of building count. */

export function trafficDensity(buildingCount: number): number {
  if (buildingCount <= 0) return 0;
  const raw = Math.log10(buildingCount + 1) * 12;
  return Math.min(80, Math.max(2, Math.round(raw)));
}

export interface TrafficCar {
  edgeId: string;
  t: number;
  speed: number;
}

export function seedTraffic(edgeIds: string[], buildingCount: number, seed: number): TrafficCar[] {
  const n = trafficDensity(buildingCount);
  if (!edgeIds.length || n === 0) return [];
  const cars: TrafficCar[] = [];
  let s = seed >>> 0;
  for (let i = 0; i < n; i++) {
    s = (Math.imul(s, 1664525) + 1013904223) >>> 0;
    const edgeId = edgeIds[s % edgeIds.length];
    if (edgeId === undefined) continue;
    cars.push({
      edgeId,
      t: (s % 1000) / 1000,
      speed: 0.05 + (s % 50) / 1000,
    });
  }
  return cars;
}
