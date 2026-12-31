/** Rich bundled demo city for Miniature Metropolis recording / ?demo=1. */

import type {
  CitySnapshotInput,
  SceneBuildingInput,
  SceneDistrictInput,
} from "./webgl2/sceneModel";

const LANGS = ["go", "ts", "tsx", "py", "rs", "sql", "md", "json"] as const;
const TIERS = ["house", "house", "midrise", "midrise", "tower", "house"] as const;

function building(
  id: string,
  path: string,
  districtId: string,
  language: string,
  tier: string,
  loc: number,
  x: number,
  z: number,
  w: number,
  d: number,
): SceneBuildingInput {
  return {
    id,
    path,
    districtId,
    language,
    tier,
    loc,
    lotStatus: "occupied",
    pos: { x, z },
    footprint: { w, d },
  };
}

function footprintFor(tier: string): { w: number; d: number } {
  if (tier === "tower") return { w: 3, d: 3 };
  if (tier === "midrise") return { w: 2.5, d: 2.5 };
  return { w: 2, d: 2 };
}

function locFor(tier: string, i: number): number {
  if (tier === "tower") return 500 + (i % 5) * 80;
  if (tier === "midrise") return 160 + (i % 4) * 40;
  return 35 + (i % 5) * 12;
}

/**
 * Build a dense multi-district demo city (~40–60 buildings) spanning several
 * languages and tiers so the diorama fills the default camera.
 */
export function createRichDemoCity(buildingCount = 48): CitySnapshotInput {
  const count = Math.max(24, Math.min(80, buildingCount));
  const districtDefs: { id: string; path: string; cols: number }[] = [
    { id: "dst_core", path: "core", cols: 4 },
    { id: "dst_web", path: "web", cols: 4 },
    { id: "dst_tools", path: "tools", cols: 3 },
    { id: "dst_pkg", path: "pkg", cols: 3 },
  ];
  const perDistrict = Math.ceil(count / districtDefs.length);
  const lot = 3.2;
  const gap = 0.6;
  const districts: SceneDistrictInput[] = [];
  const buildings: SceneBuildingInput[] = [];
  let made = 0;

  const districtCols = 2;
  districtDefs.forEach((def, di) => {
    const n = Math.min(perDistrict, count - made);
    const cols = def.cols;
    const rows = Math.max(1, Math.ceil(n / cols));
    const blockW = cols * (lot + gap) + 8;
    const blockD = rows * (lot + gap) + 8;
    const originX = (di % districtCols) * blockW;
    const originZ = Math.floor(di / districtCols) * blockD;
    const boundsW = cols * (lot + gap) + 2;
    const boundsD = rows * (lot + gap) + 2;
    const spareLots = [
      {
        x: originX + boundsW - 3,
        z: originZ + boundsD - 3,
        w: 2.5,
        d: 2.5,
      },
    ];
    districts.push({
      id: def.id,
      path: def.path,
      bounds: { x: originX, z: originZ, w: boundsW, d: boundsD },
      spareLots,
    });

    for (let i = 0; i < n; i++) {
      const tier = TIERS[(made + i) % TIERS.length] ?? "house";
      const language = LANGS[(made + i) % LANGS.length] ?? "go";
      const fp = footprintFor(tier);
      const col = i % cols;
      const row = Math.floor(i / cols);
      const x = originX + 1 + col * (lot + gap);
      const z = originZ + 1 + row * (lot + gap);
      const idx = made + i;
      buildings.push(
        building(
          `b_demo_${String(idx).padStart(3, "0")}`,
          `${def.path}/file_${String(idx)}.${language === "tsx" ? "tsx" : language}`,
          def.id,
          language,
          tier,
          locFor(tier, idx),
          x,
          z,
          fp.w,
          fp.d,
        ),
      );
    }
    made += n;
  });

  return {
    name: "demo",
    cityId: "cty_demo",
    grid: { unit: 1, roadWidth: 1.4 },
    districts,
    buildings,
  };
}

export const RICH_DEMO_CITY_SNAPSHOT = createRichDemoCity(48);
