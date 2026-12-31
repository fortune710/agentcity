/** Scene draw-call capture taken before tilt-shift postprocess overwrites renderer info. */

let capturedSceneDrawCalls: number | null = null;

export function captureSceneDrawCalls(calls: number): void {
  capturedSceneDrawCalls = calls;
}

export function resetSceneDrawCalls(): void {
  capturedSceneDrawCalls = null;
}

export function readSceneDrawCalls(fallback: number): number {
  return capturedSceneDrawCalls ?? fallback;
}

export function readPerfDrawCalls(options: {
  tiltShiftEnabled: boolean;
  fallback: number;
}): number {
  if (!options.tiltShiftEnabled) return options.fallback;
  return readSceneDrawCalls(options.fallback);
}
