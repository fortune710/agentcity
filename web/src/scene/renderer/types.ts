/** Shared renderer backend contract for WebGPU and WebGL 2.0 paths. */

export type RendererBackend = "webgpu" | "webgl2";

/** Geometry modules both backends must share — Design Plan §4.8 parity. */
export const SCENE_GEOMETRY_API = [
  "buildingKit",
  "palettes",
  "facadeShader",
  "districtLOD",
  "roadGraph",
  "scenery",
  "ambientTraffic",
] as const;

export interface SceneMaterialFactory {
  backend: RendererBackend;
  createFacadeMaterial: () => unknown;
}

export function isRendererBackend(value: string | null): value is RendererBackend {
  return value === "webgpu" || value === "webgl2";
}

/** Minimal query override so DEF-280 can demo `?renderer=webgl2`. Full detect is DEF-281. */
export function rendererFromQuery(search: string): RendererBackend {
  const value = new URLSearchParams(search.startsWith("?") ? search.slice(1) : search).get(
    "renderer",
  );
  if (isRendererBackend(value)) return value;
  return "webgl2";
}
