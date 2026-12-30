/**
 * Procedural facade parameters for TSL/WGSL node shaders.
 * WebGL 2.0 GLSL parity lands in Phase 2 — keep this module renderer-agnostic.
 */

export type FacadeParams = {
  floors: number;
  windowRhythm: number;
  tint: string;
  accent: string;
};

export function facadeParamsFromKit(
  loc: number,
  tint: string,
  accent: string,
  windowRhythm: "tight" | "wide" | "ribbon" | "sparse",
): FacadeParams {
  const floors = Math.max(1, Math.round(loc / 25));
  const rhythm =
    windowRhythm === "tight" ? 0.35 : windowRhythm === "wide" ? 0.55 : windowRhythm === "ribbon" ? 0.7 : 0.25;
  return { floors, windowRhythm: rhythm, tint, accent };
}
