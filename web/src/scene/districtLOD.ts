/** Distance thresholds for collapsing buildings into district massing. */

export const DISTRICT_LOD_DISTANCE = 180;

export function shouldUseDistrictLOD(cameraDistance: number): boolean {
  return cameraDistance >= DISTRICT_LOD_DISTANCE;
}

export type DistrictMassing = {
  districtId: string;
  height: number;
  color: string;
};

export function mergeDistrictMassing(
  buildings: Array<{ districtId: string; loc: number; language: string }>,
  palette: (lang: string) => { accent: string },
): DistrictMassing[] {
  const groups = new Map<string, { loc: number; language: string; count: number }>();
  for (const b of buildings) {
    const g = groups.get(b.districtId) ?? { loc: 0, language: b.language, count: 0 };
    g.loc += b.loc;
    g.count += 1;
    groups.set(b.districtId, g);
  }
  return [...groups.entries()].map(([districtId, g]) => ({
    districtId,
    height: Math.max(4, Math.log2(g.loc + 1) * 3),
    color: palette(g.language).accent,
  }));
}
