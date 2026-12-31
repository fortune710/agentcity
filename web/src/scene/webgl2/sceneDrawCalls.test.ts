import { afterEach, describe, expect, it } from "vitest";
import { captureSceneDrawCalls, readPerfDrawCalls, resetSceneDrawCalls } from "./sceneDrawCalls";

describe("sceneDrawCalls", () => {
  afterEach(() => {
    resetSceneDrawCalls();
  });

  it("returns the captured city-scene draw count while tilt-shift is active", () => {
    captureSceneDrawCalls(11);
    expect(readPerfDrawCalls({ tiltShiftEnabled: true, fallback: 1 })).toBe(11);
  });

  it("keeps sampling the renderer fallback when tilt-shift is disabled", () => {
    captureSceneDrawCalls(11);
    expect(readPerfDrawCalls({ tiltShiftEnabled: false, fallback: 8 })).toBe(8);
  });

  it("falls back when tilt-shift is enabled but no scene capture has landed yet", () => {
    expect(readPerfDrawCalls({ tiltShiftEnabled: true, fallback: 8 })).toBe(8);
  });
});
