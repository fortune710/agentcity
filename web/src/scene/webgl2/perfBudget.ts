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
  /** Size along X and Z, and the tallest building. Default to a flat square of `span`. */
  width?: number;
  depth?: number;
  height?: number;
}

export interface Viewport {
  width: number;
  height: number;
}

export interface CameraFraming {
  position: [number, number, number];
  lookAt: [number, number, number];
  zoom: number;
  camDist: number;
  far: number;
}

/** The closest-in zoom a large city gets before it no longer fits the screen. */
const CLOSE_UP_MIN_ZOOM = 16;

/** Zoom at which the whole city, seen at 45° and from above, lands on screen. */
function fitZoom(extent: CityExtent, viewport: Viewport, camDist: number): number {
  const width = extent.width ?? extent.span;
  const depth = extent.depth ?? extent.span;
  const elevation = Math.atan2(1.15 * camDist - 0.5, Math.hypot(0.55, 0.55) * camDist);
  // The ground rectangle shows as a diamond this wide.
  const across = (width + depth) * Math.SQRT1_2;
  const upright = across * Math.sin(elevation) + 2 * (extent.height ?? 0) * Math.cos(elevation);
  // Leave a margin for the roads and shoreline around the districts.
  return 0.9 * Math.min(viewport.width / across, viewport.height / upright);
}

export function cameraFraming(
  extent: CityExtent,
  buildingCount: number,
  viewport?: Viewport,
): CameraFraming {
  // Steep three-quarter aerial so the ground fills the frame (shallow angles
  // leave a huge clear-color "sky" band under the ground horizon).
  const span = Math.max(extent.span, 12);
  const zoomBase = buildingCount > 80 ? 700 : 900;
  const closeUp = Math.max(CLOSE_UP_MIN_ZOOM, Math.min(48, zoomBase / span));
  // Past the close-up range the city would be cropped, so frame its bounds.
  const tooLarge = zoomBase / span < CLOSE_UP_MIN_ZOOM;
  // Distance does not change an orthographic picture. A city framed whole needs
  // the camera well back, or the ground at the bottom of the screen is clipped.
  const camDist = tooLarge ? Math.max(40, span) : Math.max(18, Math.min(40, span * 0.55 + 8));
  const zoom =
    viewport && tooLarge ? Math.min(closeUp, fitZoom(extent, viewport, camDist)) : closeUp;
  return {
    position: [extent.cx + camDist * 0.55, camDist * 1.15, extent.cz + camDist * 0.55],
    lookAt: [extent.cx, 0.5, extent.cz],
    zoom,
    camDist,
    far: Math.max(4000, camDist * 4),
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
