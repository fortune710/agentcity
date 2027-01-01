import { asArchetype, selectKit, type Archetype, type KitSelection } from "../buildingKit";
import {
  densifyDistrictBounds,
  relocateBuildingsToDenseDistricts,
  sidewalksForDistricts,
  type SidewalkSegment,
} from "../denseLayout";
import { RICH_DEMO_CITY_SNAPSHOT } from "../demoCity";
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
  sidewalks: SidewalkSegment[];
  water: WaterPlane[];
  traffic: TrafficCar[];
  massing: DistrictMassing[];
  districts: DistrictBounds[];
}

/** Rich bundled demo city (30–80 buildings) for ?demo=1 recording. */
export const DEMO_CITY_SNAPSHOT = RICH_DEMO_CITY_SNAPSHOT;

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
  let buildings: SceneBuilding[] = occupied.map((b, index) => {
    const loc = b.loc ?? 20;
    const tier = asArchetype(b.tier, loc);
    const kit = selectKit(b.id, tier, loc);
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
      height: kit.massing.height,
      kit,
      palette,
      facade: facadeParamsFromKit(loc, palette.facade, palette.accent, kit.windowRhythm),
    };
  });
  const rawDistricts = normalizeDistricts(snapshot, buildings);
  // Spare lots count towards a district's size, so their scenery stays inside it.
  const spareLots = (snapshot.districts ?? []).flatMap((district) =>
    (district.spareLots ?? []).map((lot) => ({ ...lot, districtId: district.id })),
  );
  const denseDistricts = densifyDistrictBounds(rawDistricts, [...buildings, ...spareLots], {
    pad: 1.1,
    minEdge: 6,
    gapX: Math.max(2.4, (snapshot.grid?.roadWidth ?? 1.4) + 1.2),
  });
  const relocated = relocateBuildingsToDenseDistricts(buildings, rawDistricts, denseDistricts);
  buildings = buildings.map((b, i) => {
    const next = relocated[i];
    if (!next) return b;
    return { ...b, x: next.x, z: next.z };
  });
  const districts = denseDistricts;

  const lots: SceneLot[] = [];
  for (const district of snapshot.districts ?? []) {
    for (const lot of district.spareLots ?? []) {
      const dest = districts.find((d) => d.id === district.id);
      const src = rawDistricts.find((d) => d.id === district.id);
      const dx = dest && src ? dest.x - src.x : 0;
      const dz = dest && src ? dest.z - src.z : 0;
      lots.push({
        x: lot.x + dx,
        z: lot.z + dz,
        empty: false,
        kind: lotScenery(cityId, { x: lot.x + dx, z: lot.z + dz }, false),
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
  const roadWidth = Math.min(1.6, snapshot.grid?.roadWidth ?? 1.4);
  const roads = buildRoadGraph(districts, roadWidth);
  const sidewalks = sidewalksForDistricts(districts, { curb: 0.5 });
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
    sidewalks,
    water: outerWater(districts),
    traffic,
    massing: mergeDistrictMassing(
      buildings.map((b) => ({ districtId: b.districtId, loc: b.loc, language: b.language })),
      (lang) => paletteFor(lang),
    ),
    districts,
  };
}
