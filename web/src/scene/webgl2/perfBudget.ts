/** Integrated-GPU performance budget for the WebGL 2.0 Miniature Metropolis path. */

export const TARGET_FPS = 45;
export const STEP_DOWN_FPS = 40;
export const STEP_UP_FPS = 55;
export const STEP_DOWN_HOLD_MS = 3000;
export const STEP_UP_HOLD_MS = 3000;
export const MAX_DRAW_CALLS = 35;
export const BENCHMARK_BUILDING_COUNT = 5000;
export const MAX_BENCHMARK_BUILDINGS = 10_000;

export type QualityTier = "high" | "medium" | "low";

export interface QualitySettings {
  tier: QualityTier;
  shadowMapSize: number;
  dprMax: number;
  antialias: boolean;
  shadows: boolean;
}

export interface DrawCallCounts {
  buildings: number;
  roads: number;
  lots: number;
  water: number;
  traffic: number;
  massing: number;
  markers: number;
  trees: number;
  contactShadows?: number;
}

const TIER_SETTINGS: Record<QualityTier, QualitySettings> = {
  high: { tier: "high", shadowMapSize: 2048, dprMax: 2, antialias: true, shadows: true },
  medium: { tier: "medium", shadowMapSize: 1024, dprMax: 1.5, antialias: true, shadows: true },
  low: { tier: "low", shadowMapSize: 512, dprMax: 1, antialias: false, shadows: true },
};

export function settingsForTier(tier: QualityTier): QualitySettings {
  return TIER_SETTINGS[tier];
}

export function clampDpr(devicePixelRatio: number, maxDpr: number): number {
  const raw = devicePixelRatio > 0 ? devicePixelRatio : 1;
  const cap = maxDpr > 0 ? maxDpr : 1;
  return Math.min(raw, cap);
}

/** Instanced batches: ground + buildings + roads + lots + water + traffic + massing + markers + trees + contact shadows. */
export function estimateDrawCalls(counts: DrawCallCounts): number {
  let draws = 1; // ground plane
  if (counts.buildings > 0) draws += 1;
  if (counts.roads > 0) draws += 1;
  if (counts.lots > 0) draws += 1;
  if (counts.water > 0) draws += 1;
  if (counts.traffic > 0) draws += 1;
  if (counts.massing > 0) draws += 1;
  if (counts.markers > 0) draws += 1;
  if (counts.trees > 0) draws += 1;
  if ((counts.contactShadows ?? 0) > 0) draws += 1;
  return draws;
}

export { captureSceneDrawCalls, readSceneDrawCalls, resetSceneDrawCalls } from "./sceneDrawCalls";

export interface BuildingInstanceRefill {
  buildings: readonly unknown[];
  previousBuildings: readonly unknown[] | null;
  cameraX: number;
  cameraZ: number;
  previousCameraX: number;
  previousCameraZ: number;
  keepAll: boolean;
}

/** Benchmark (`keepAll`) can skip matrix rebuilds when the city and camera are unchanged. */
export function shouldRefillBuildingInstances(state: BuildingInstanceRefill): boolean {
  if (!state.keepAll) return true;
  if (state.previousBuildings !== state.buildings) return true;
  if (state.cameraX !== state.previousCameraX || state.cameraZ !== state.previousCameraZ) {
    return true;
  }
  return false;
}

export function isWithinDrawBudget(drawCalls: number): boolean {
  return drawCalls <= MAX_DRAW_CALLS;
}

export function nextLowerTier(tier: QualityTier): QualityTier {
  if (tier === "high") return "medium";
  return "low";
}

export function nextHigherTier(tier: QualityTier): QualityTier {
  if (tier === "low") return "medium";
  return "high";
}

export interface Aabb {
  minX: number;
  minZ: number;
  maxX: number;
  maxZ: number;
}

/** Coarse XZ frustum test used to skip off-camera instance work. */
export function aabbVisible(
  box: Aabb,
  view: { minX: number; minZ: number; maxX: number; maxZ: number },
): boolean {
  return (
    box.maxX >= view.minX && box.minX <= view.maxX && box.maxZ >= view.minZ && box.minZ <= view.maxZ
  );
}

export function qualityFromQuery(search: string): QualityTier | null {
  const params = new URLSearchParams(search.startsWith("?") ? search.slice(1) : search);
  const value = params.get("quality");
  if (value === "high" || value === "medium" || value === "low") return value;
  return null;
}

export function simulateFpsFromQuery(search: string): number | null {
  const params = new URLSearchParams(search.startsWith("?") ? search.slice(1) : search);
  const raw = params.get("simulateFps");
  if (raw === null) return null;
  const n = Number(raw);
  if (!Number.isFinite(n) || n <= 0) return null;
  return n;
}

export function benchmarkCountFromQuery(search: string): number | null {
  const params = new URLSearchParams(search.startsWith("?") ? search.slice(1) : search);
  const raw = params.get("benchmark");
  if (raw === null) return null;
  if (raw === "1" || raw === "true") return BENCHMARK_BUILDING_COUNT;
  const n = Number(raw);
  if (!Number.isFinite(n) || n <= 0) return null;
  const count = Math.floor(n);
  if (!Number.isSafeInteger(count) || count < 1 || count > MAX_BENCHMARK_BUILDINGS) return null;
  return count;
}

export interface CityExtent {
  cx: number;
  cz: number;
  span: number;
}

export interface CameraFraming {
  position: [number, number, number];
  lookAt: [number, number, number];
  zoom: number;
  camDist: number;
}

export function cameraFraming(extent: CityExtent, buildingCount: number): CameraFraming {
  // Fit the densified city into the orthographic view; avoid pulling so far back
  // that a handful of blocks become tiny postage stamps.
  const camDist = Math.max(28, Math.min(72, extent.span * 0.95 + 8));
  const zoom =
    buildingCount > 80
      ? Math.max(2.2, 380 / Math.max(extent.span, 1))
      : Math.max(8, Math.min(22, 320 / Math.max(extent.span, 1)));
  return {
    position: [extent.cx + camDist * 0.85, camDist * 0.75, extent.cz + camDist * 0.85],
    lookAt: [extent.cx, 0, extent.cz],
    zoom,
    camDist,
  };
}

export function framingDistance(camDist: number): number {
  return Math.hypot(camDist, camDist * 0.9, camDist);
}

/** Collapse to massing only after the camera pulls back past the fitted city view. */
export function shouldUseCityDistrictLOD(
  distanceToCenter: number,
  fittedDistance: number,
  lodDistance = 180,
): boolean {
  return distanceToCenter >= Math.max(lodDistance, fittedDistance * 1.35);
}
