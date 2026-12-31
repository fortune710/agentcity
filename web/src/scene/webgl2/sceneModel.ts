import { selectKit, type Archetype, type KitSelection } from "../buildingKit";
import { facadeParamsFromKit, type FacadeParams } from "../facadeShader";
import { paletteFor, type Palette } from "../palettes";
import { buildRoadGraph, type DistrictBounds, type RoadGraph } from "../roadGraph";
import { lotScenery, outerWater, type LotKind, type WaterPlane } from "../scenery";
import { seedTraffic, type TrafficCar } from "../ambientTraffic";
import { mergeDistrictMassing, type DistrictMassing } from "../districtLOD";

export interface ScenePos {
  x: number;
  z: number;
}
export interface SceneFootprint {
  w: number;
  d: number;
}
export interface SceneBuildingInput {
  id: string;
  path?: string;
  districtId?: string;
  language: string;
  tier: string;
  loc?: number;
  lotStatus?: string;
  pos?: ScenePos;
  footprint?: SceneFootprint;
}
export interface SceneDistrictInput {
  id: string;
  path?: string;
  bounds: { x: number; z: number; w: number; d: number };
  spareLots?: { x: number; z: number; w: number; d: number }[];
}
export interface CitySnapshotInput {
  name?: string;
  cityId?: string;
  grid?: { unit: number; roadWidth: number };
  districts?: SceneDistrictInput[];
  buildings: SceneBuildingInput[];
}

export interface SceneBuilding {
  id: string;
  path: string;
  districtId: string;
  language: string;
  tier: Archetype;
  loc: number;
  x: number;
  z: number;
  w: number;
  d: number;
  height: number;
  kit: KitSelection;
  palette: Palette;
  facade: FacadeParams;
}

export interface SceneLot {
  x: number;
  z: number;
  kind: LotKind;
  empty: boolean;
}

export interface CitySceneModel {
  cityId: string;
  name: string;
  buildings: SceneBuilding[];
  lots: SceneLot[];
  roads: RoadGraph;
  water: WaterPlane[];
  traffic: TrafficCar[];
  massing: DistrictMassing[];
  districts: DistrictBounds[];
}

export const DEMO_CITY_SNAPSHOT: Required<
  Pick<CitySnapshotInput, "name" | "cityId" | "grid" | "districts" | "buildings">
> = {
  name: "demo",
  cityId: "cty_demo",
  grid: { unit: 1, roadWidth: 2 },
  districts: [
    {
      id: "dst_core",
      path: "core",
      bounds: { x: 0, z: 0, w: 24, d: 18 },
      spareLots: [{ x: 18, z: 12, w: 4, d: 4 }],
    },
    {
      id: "dst_web",
      path: "web",
      bounds: { x: 32, z: 0, w: 20, d: 16 },
      spareLots: [{ x: 46, z: 10, w: 4, d: 4 }],
    },
  ],
  buildings: [
    building("b_go_main", "core/main.go", "dst_core", "go", "midrise", 220, 2, 2, 3, 3),
    building("b_go_scan", "core/scan.go", "dst_core", "go", "house", 80, 8, 2, 2, 2),
    building("b_ts_app", "web/src/App.tsx", "dst_web", "ts", "house", 64, 34, 3, 2, 2),
    building("b_py_cli", "tools/cli.py", "dst_core", "py", "house", 40, 2, 8, 2, 2),
    building("b_rs_eng", "engine/lib.rs", "dst_web", "rs", "tower", 640, 40, 4, 3, 3),
    building("b_md_readme", "README.md", "dst_web", "md", "house", 30, 34, 9, 2, 2),
  ],
};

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

function asTier(tier: string): Archetype {
  if (tier === "midrise" || tier === "tower") return tier;
  return "house";
}

function heightFor(tier: Archetype, loc: number): number {
  const floors = Math.max(1, Math.round(loc / 25));
  if (tier === "tower") return Math.max(14, floors * 1.15);
  if (tier === "midrise") return Math.max(7, floors * 0.95);
  return Math.max(2.2, floors * 0.7);
}

function fallbackPos(index: number): ScenePos {
  return { x: (index % 8) * 4, z: Math.floor(index / 8) * 4 };
}

function normalizeDistricts(
  snapshot: CitySnapshotInput,
  buildings: SceneBuilding[],
): DistrictBounds[] {
  if (snapshot.districts?.length) {
    return snapshot.districts.map((d) => ({
      id: d.id,
      x: d.bounds.x,
      z: d.bounds.z,
      w: d.bounds.w,
      d: d.bounds.d,
    }));
  }
  if (!buildings.length) return [{ id: "dst_city", x: 0, z: 0, w: 16, d: 16 }];
  let minX = Infinity;
  let minZ = Infinity;
  let maxX = -Infinity;
  let maxZ = -Infinity;
  for (const b of buildings) {
    minX = Math.min(minX, b.x);
    minZ = Math.min(minZ, b.z);
    maxX = Math.max(maxX, b.x + b.w);
    maxZ = Math.max(maxZ, b.z + b.d);
  }
  return [{ id: "dst_city", x: minX - 2, z: minZ - 2, w: maxX - minX + 4, d: maxZ - minZ + 4 }];
}

export function buildCitySceneModel(snapshot: CitySnapshotInput): CitySceneModel {
  const cityId = snapshot.cityId ?? "cty_local";
  const occupied = snapshot.buildings.filter((b) => (b.lotStatus ?? "occupied") !== "empty");
  const buildings: SceneBuilding[] = occupied.map((b, index) => {
    const tier = asTier(b.tier);
    const loc = b.loc ?? 20;
    const kit = selectKit(b.id, tier);
    const palette = paletteFor(b.language);
    const pos = b.pos ?? fallbackPos(index);
    const footprint = b.footprint ?? { w: 2, d: 2 };
    return {
      id: b.id,
      path: b.path ?? b.id,
      districtId: b.districtId ?? "dst_city",
      language: b.language,
      tier,
      loc,
      x: pos.x,
      z: pos.z,
      w: footprint.w,
      d: footprint.d,
      height: heightFor(tier, loc),
      kit,
      palette,
      facade: facadeParamsFromKit(loc, palette.facade, palette.accent, kit.windowRhythm),
    };
  });
  const districts = normalizeDistricts(snapshot, buildings);
  const lots: SceneLot[] = [];
  for (const district of snapshot.districts ?? []) {
    for (const lot of district.spareLots ?? []) {
      lots.push({
        x: lot.x,
        z: lot.z,
        empty: false,
        kind: lotScenery(cityId, { x: lot.x, z: lot.z }, false),
      });
    }
  }
  for (const b of snapshot.buildings) {
    if (b.lotStatus !== "empty" || !b.pos) continue;
    lots.push({
      x: b.pos.x,
      z: b.pos.z,
      empty: true,
      kind: lotScenery(cityId, b.pos, true),
    });
  }
  const roads = buildRoadGraph(districts, snapshot.grid?.roadWidth ?? 2);
  const traffic = seedTraffic(
    roads.edges.map((e) => e.id),
    buildings.length,
    42,
  );
  return {
    cityId,
    name: snapshot.name ?? "AgentCity",
    buildings,
    lots,
    roads,
    water: outerWater(districts),
    traffic,
    massing: mergeDistrictMassing(
      buildings.map((b) => ({ districtId: b.districtId, loc: b.loc, language: b.language })),
      (lang) => paletteFor(lang),
    ),
    districts,
  };
}
