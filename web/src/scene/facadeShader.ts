/**
 * Procedural facade parameters for TSL/WGSL node shaders.
 * WebGL 2.0 GLSL parity lands in Phase 2 — keep this module renderer-agnostic.
 */

export interface FacadeParams {
  floors: number;
  windowRhythm: number;
  tint: string;
  accent: string;
}

export function facadeParamsFromKit(
  loc: number,
  tint: string,
  accent: string,
  windowRhythm: "tight" | "wide" | "ribbon" | "sparse",
): FacadeParams {
  const floors = Math.max(1, Math.round(loc / 25));
  const rhythmByKind: Record<typeof windowRhythm, number> = {
    tight: 0.35,
    wide: 0.55,
    ribbon: 0.7,
    sparse: 0.25,
  };
  return { floors, windowRhythm: rhythmByKind[windowRhythm], tint, accent };
}
