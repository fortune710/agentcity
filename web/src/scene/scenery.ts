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

/** Outer canal/river bands with a soft shoreline margin around the city. */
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
  const spanX = maxX - minX;
  const pad = 5;
  const river = 4.2;
  return [
    // South river with shoreline setback from the first district ring
    { x: minX - pad, z: minZ - river - 1.5, w: spanX + pad * 2, d: river },
    // North canal
    { x: minX - pad, z: maxZ + 1.2, w: spanX + pad * 2, d: river * 0.7 },
    // West shoreline spur
    { x: minX - river - 1.2, z: minZ - 1, w: river, d: maxZ - minZ + 2 },
  ];
}
