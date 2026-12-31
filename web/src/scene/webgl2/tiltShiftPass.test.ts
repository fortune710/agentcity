import { describe, expect, it, vi } from "vitest";
import {
  TILT_SHIFT_BLUR_FRAGMENT,
  TILT_SHIFT_COMPOSITE_FRAGMENT,
  TILT_SHIFT_DEFAULTS,
  TILT_SHIFT_VERTEX,
  createTiltShiftPass,
  focalBandWeight,
  separableBlurOffsets,
  tiltShiftBlurRadius,
} from "./tiltShiftPass";

describe("tiltShiftPass", () => {
  it("keeps the vertical focal band sharp and blurs toward the top and bottom", () => {
    const center = TILT_SHIFT_DEFAULTS.focusCenter;
    const half = TILT_SHIFT_DEFAULTS.bandHalfWidth;
    expect(focalBandWeight(center)).toBe(0);
    expect(focalBandWeight(center + half * 0.5)).toBe(0);
    expect(focalBandWeight(0)).toBeGreaterThan(0.85);
    expect(focalBandWeight(1)).toBeGreaterThan(0.85);
    expect(focalBandWeight(0)).toBeGreaterThan(focalBandWeight(center + half + 0.05));
    expect(tiltShiftBlurRadius(center)).toBe(0);
    expect(tiltShiftBlurRadius(0)).toBeGreaterThan(tiltShiftBlurRadius(0.2));
    expect(tiltShiftBlurRadius(0, true)).toBeLessThan(tiltShiftBlurRadius(0, false));
  });

  it("uses a 2-pass separable blur (horizontal then vertical)", () => {
    const horizontal = separableBlurOffsets(4, "horizontal");
    const vertical = separableBlurOffsets(4, "vertical");
    expect(horizontal.length).toBeGreaterThan(1);
    expect(vertical.length).toBe(horizontal.length);
    for (const sample of horizontal) {
      expect(sample.dy).toBe(0);
    }
    for (const sample of vertical) {
      expect(sample.dx).toBe(0);
    }
    expect(horizontal.some((s) => s.dx !== 0)).toBe(true);
    expect(vertical.some((s) => s.dy !== 0)).toBe(true);
  });

  it("declares GLSL 300 es shaders for the two blur passes and the composite", () => {
    expect(TILT_SHIFT_VERTEX.startsWith("#version 300 es")).toBe(true);
    expect(TILT_SHIFT_VERTEX).not.toMatch(/in vec3 position/);
    expect(TILT_SHIFT_BLUR_FRAGMENT).not.toMatch(/\bvec2 step\b/);
    expect(TILT_SHIFT_BLUR_FRAGMENT.startsWith("#version 300 es")).toBe(true);
    expect(TILT_SHIFT_COMPOSITE_FRAGMENT.startsWith("#version 300 es")).toBe(true);
    expect(TILT_SHIFT_BLUR_FRAGMENT).toMatch(/uDirection/);
    expect(TILT_SHIFT_COMPOSITE_FRAGMENT).toMatch(/uFocusCenter/);
    expect(TILT_SHIFT_COMPOSITE_FRAGMENT).toMatch(/uBandHalfWidth/);
  });

  it("allocates ping-pong targets and disposes them without leaking", () => {
    const pass = createTiltShiftPass(320, 180);
    expect(pass.width).toBe(320);
    expect(pass.height).toBe(180);
    expect(pass.passes).toBe(2);
    pass.resize(640, 360);
    expect(pass.width).toBe(640);
    expect(pass.height).toBe(360);
    const dispose = vi.spyOn(pass, "dispose");
    pass.dispose();
    expect(dispose).toHaveBeenCalledTimes(1);
    expect(pass.disposed).toBe(true);
  });
});
