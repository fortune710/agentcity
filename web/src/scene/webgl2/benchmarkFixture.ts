import { logBenchmarkSampled } from "../../state/clientLogger";
import {
  BENCHMARK_BUILDING_COUNT,
  TARGET_FPS,
  isWithinDrawBudget,
  type QualityTier,
} from "./perfBudget";
import type { CitySnapshotInput, SceneBuildingInput, SceneDistrictInput } from "./sceneModel";

const LANGUAGES = ["go", "ts", "py", "rs", "md"] as const;
const TIERS = ["house", "midrise", "tower"] as const;
const BUILDINGS_PER_DISTRICT = 250;
const GRID_COLS = 25;
const LOT = 4;

export interface FixtureValidation {
  ok: boolean;
  buildingCount: number;
  errors: string[];
}

export interface BenchmarkSampleInput {
  fpsAvg: number;
  drawCalls: number;
  shadowMapSize: number;
  qualityTier: QualityTier;
  durationMs: number;
  cityId: string;
}

export interface BenchmarkSample {
  fpsAvg: number;
  drawCalls: number;
  shadowMapSize: number;
  qualityTier: QualityTier;
  durationMs: number;
  cityId: string;
  withinBudget: boolean;
  meetsFpsTarget: boolean;
  log: () => Promise<void>;
}

function languageAt(index: number): string {
  return LANGUAGES[index % LANGUAGES.length] ?? "go";
}

function tierAt(index: number): string {
  return TIERS[index % TIERS.length] ?? "house";
}

export function createBenchmarkSnapshot(
  buildingCount = BENCHMARK_BUILDING_COUNT,
): CitySnapshotInput {
  const districtCount = Math.max(1, Math.ceil(buildingCount / BUILDINGS_PER_DISTRICT));
  const districts: SceneDistrictInput[] = [];
  const buildings: SceneBuildingInput[] = [];
  const districtSpan = GRID_COLS * LOT;

  for (let d = 0; d < districtCount; d++) {
    const originX = (d % 4) * (districtSpan + 8);
    const originZ = Math.floor(d / 4) * (districtSpan + 8);
    districts.push({
      id: `dst_bench_${String(d)}`,
      path: `bench/${String(d)}`,
      bounds: { x: originX, z: originZ, w: districtSpan, d: districtSpan },
      spareLots: [{ x: originX + districtSpan - LOT, z: originZ + districtSpan - LOT, w: 4, d: 4 }],
    });
  }

  for (let i = 0; i < buildingCount; i++) {
    const districtIndex = Math.floor(i / BUILDINGS_PER_DISTRICT);
    const local = i % BUILDINGS_PER_DISTRICT;
    const district = districts[districtIndex];
    const originX = district?.bounds.x ?? 0;
    const originZ = district?.bounds.z ?? 0;
    const col = local % GRID_COLS;
    const row = Math.floor(local / GRID_COLS);
    buildings.push({
      id: `b_bench_${String(i)}`,
      path: `bench/${String(districtIndex)}/f${String(i)}.go`,
      districtId: district?.id ?? "dst_bench_0",
      language: languageAt(i),
      tier: tierAt(i),
      loc: 40 + (i % 200),
      lotStatus: "occupied",
      pos: { x: originX + col * LOT, z: originZ + row * LOT },
      footprint: { w: 2, d: 2 },
    });
  }

  return {
    name: "benchmark-5000",
    cityId: "cty_bench_5000",
    grid: { unit: 1, roadWidth: 2 },
    districts,
    buildings,
  };
}

export function validateBenchmarkFixture(
  snapshot: CitySnapshotInput,
  expectedCount = BENCHMARK_BUILDING_COUNT,
): FixtureValidation {
  const errors: string[] = [];
  const buildings = snapshot.buildings;
  if (buildings.length !== expectedCount) {
    errors.push(`expected ${String(expectedCount)} buildings, got ${String(buildings.length)}`);
  }
  const ids = new Set<string>();
  for (const building of buildings) {
    if (ids.has(building.id)) errors.push(`duplicate building id ${building.id}`);
    ids.add(building.id);
    if (!building.pos) errors.push(`missing pos for ${building.id}`);
    if (!building.footprint) errors.push(`missing footprint for ${building.id}`);
  }
  if (!snapshot.cityId) errors.push("missing cityId");
  if (!snapshot.districts?.length) errors.push("missing districts");
  return { ok: errors.length === 0, buildingCount: buildings.length, errors };
}

export function sampleBenchmark(input: BenchmarkSampleInput): BenchmarkSample {
  return {
    ...input,
    withinBudget: isWithinDrawBudget(input.drawCalls),
    meetsFpsTarget: input.fpsAvg >= TARGET_FPS,
    log: async () => {
      await logBenchmarkSampled({
        renderer: "webgl2",
        city_id: input.cityId,
        fps_avg: input.fpsAvg,
        draw_calls: input.drawCalls,
        shadow_map_size: input.shadowMapSize,
        quality_tier: input.qualityTier,
        duration_ms: input.durationMs,
      });
    },
  };
}
