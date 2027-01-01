/** Client-side district densification so blocks hug their buildings. */

export interface LayoutBuilding {
  districtId: string;
  x: number;
  z: number;
  w: number;
  d: number;
}

export interface LayoutDistrict {
  id: string;
  x: number;
  z: number;
  w: number;
  d: number;
}

export interface DenseLayoutOptions {
  /** Padding around occupied footprints inside a district. */
  pad?: number;
  /** Minimum district edge length. */
  minEdge?: number;
  /** Gap between adjacent densified districts along X. */
  gapX?: number;
  /** Street / curb inset used when deriving sidewalks. */
  curb?: number;
}

export interface SidewalkSegment {
  x: number;
  z: number;
  w: number;
  d: number;
}

const DEFAULTS = { pad: 1.2, minEdge: 6, gapX: 3.5, curb: 0.55 };

/**
 * Shrink (and optionally re-pack) district bounds so they tightly wrap the
 * buildings they contain. Empty districts keep a compact plaza footprint.
 */
export function densifyDistrictBounds(
  districts: LayoutDistrict[],
  buildings: LayoutBuilding[],
  opts: DenseLayoutOptions = {},
): LayoutDistrict[] {
  const pad = opts.pad ?? DEFAULTS.pad;
  const minEdge = opts.minEdge ?? DEFAULTS.minEdge;
  const gapX = opts.gapX ?? DEFAULTS.gapX;
  if (!districts.length) return [];

  const byDistrict = new Map<string, LayoutBuilding[]>();
  for (const b of buildings) {
    const list = byDistrict.get(b.districtId) ?? [];
    list.push(b);
    byDistrict.set(b.districtId, list);
  }

  const locals: LayoutDistrict[] = [];
  const sorted = [...districts].sort((a, b) => a.id.localeCompare(b.id));

  for (const d of sorted) {
    const members = byDistrict.get(d.id) ?? [];
    if (!members.length) {
      locals.push({ id: d.id, x: 0, z: 0, w: minEdge, d: minEdge });
      continue;
    }
    let minX = Infinity;
    let minZ = Infinity;
    let maxX = -Infinity;
    let maxZ = -Infinity;
    for (const b of members) {
      minX = Math.min(minX, b.x);
      minZ = Math.min(minZ, b.z);
      maxX = Math.max(maxX, b.x + b.w);
      maxZ = Math.max(maxZ, b.z + b.d);
    }
    locals.push({
      id: d.id,
      x: minX - pad,
      z: minZ - pad,
      w: Math.max(minEdge, maxX - minX + pad * 2),
      d: Math.max(minEdge, maxZ - minZ + pad * 2),
    });
  }

  return packIntoRows(locals, gapX);
}

/**
 * Lay districts out in rows of roughly equal width, so one very large district
 * does not set the size of every cell. Same-sized districts form a square grid.
 */
function packIntoRows(districts: LayoutDistrict[], gap: number): LayoutDistrict[] {
  const cols = Math.ceil(Math.sqrt(districts.length));
  const meanW = districts.reduce((sum, d) => sum + d.w, 0) / districts.length;
  const rowWidth = Math.max(cols * (meanW + gap), ...districts.map((d) => d.w));
  let x = 0;
  let z = 0;
  let rowDepth = 0;
  return districts.map((district) => {
    if (x > 0 && x + district.w > rowWidth) {
      x = 0;
      z += rowDepth + gap;
      rowDepth = 0;
    }
    const placed = { ...district, x, z };
    x += district.w + gap;
    rowDepth = Math.max(rowDepth, district.d);
    return placed;
  });
}

/** Re-place buildings into densified district origins (same relative offsets). */
export function relocateBuildingsToDenseDistricts(
  buildings: LayoutBuilding[],
  before: LayoutDistrict[],
  after: LayoutDistrict[],
): LayoutBuilding[] {
  const beforeMap = new Map(before.map((d) => [d.id, d]));
  const afterMap = new Map(after.map((d) => [d.id, d]));
  return buildings.map((b) => {
    const prev = beforeMap.get(b.districtId);
    const next = afterMap.get(b.districtId);
    if (!prev || !next) return b;
    return {
      ...b,
      x: b.x - prev.x + next.x,
      z: b.z - prev.z + next.z,
    };
  });
}

/** Derive sidewalk/curb ribbons just inside each district perimeter. */
export function sidewalksForDistricts(
  districts: LayoutDistrict[],
  opts: DenseLayoutOptions = {},
): SidewalkSegment[] {
  const curb = opts.curb ?? DEFAULTS.curb;
  const out: SidewalkSegment[] = [];
  for (const d of districts) {
    const inset = curb * 0.5;
    out.push(
      { x: d.x + inset, z: d.z - curb * 0.5, w: d.w - inset * 2, d: curb },
      { x: d.x + inset, z: d.z + d.d - curb * 0.5, w: d.w - inset * 2, d: curb },
      { x: d.x - curb * 0.5, z: d.z + inset, w: curb, d: d.d - inset * 2 },
      { x: d.x + d.w - curb * 0.5, z: d.z + inset, w: curb, d: d.d - inset * 2 },
    );
  }
  return out;
}

/** True when a densified district is meaningfully smaller than the source bounds. */
export function isTighterThan(before: LayoutDistrict, after: LayoutDistrict): boolean {
  return after.w * after.d < before.w * before.d * 0.85;
}
