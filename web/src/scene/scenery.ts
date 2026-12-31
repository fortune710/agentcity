export type LotKind = "park" | "trees" | "plaza" | "cleared";

export interface LotCoord {
  x: number;
  z: number;
}

function fnv1a32(input: string): number {
  let h = 0x811c9dc5;
  for (let i = 0; i < input.length; i++) {
    h ^= input.charCodeAt(i);
    h = Math.imul(h, 0x01000193);
  }
  return h >>> 0;
}

const KINDS: LotKind[] = ["park", "trees", "plaza", "cleared"];

/** Deterministic scenery for spare/empty lots from cityId + lotCoord. */
export function lotScenery(cityId: string, lot: LotCoord, empty: boolean): LotKind {
  if (empty) {
    const h = fnv1a32(`${cityId}|empty|${String(lot.x)},${String(lot.z)}`);
    return h % 2 === 0 ? "cleared" : "park";
  }
  const h = fnv1a32(`${cityId}|spare|${String(lot.x)},${String(lot.z)}`);
  return KINDS[h % KINDS.length] ?? "park";
}

export interface WaterPlane {
  x: number;
  z: number;
  w: number;
  d: number;
}

/** Outer canal/water band around the city extent. */
export function outerWater(
  districts: { x: number; z: number; w: number; d: number }[],
): WaterPlane[] {
  if (!districts.length) return [];
  let minX = Infinity,
    minZ = Infinity,
    maxX = -Infinity,
    maxZ = -Infinity;
  for (const d of districts) {
    minX = Math.min(minX, d.x);
    minZ = Math.min(minZ, d.z);
    maxX = Math.max(maxX, d.x + d.w);
    maxZ = Math.max(maxZ, d.z + d.d);
  }
  const pad = 8;
  return [
    { x: minX - pad, z: minZ - pad, w: maxX - minX + pad * 2, d: 3 },
    { x: minX - pad, z: maxZ + 2, w: maxX - minX + pad * 2, d: 3 },
  ];
}
