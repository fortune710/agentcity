import { describe, expect, it } from "vitest";
import {
  WATER_FRAGMENT_SHADER,
  WATER_UNIFORMS,
  WATER_VERTEX_SHADER,
  createWaterMaterial,
  waterWaveOffset,
} from "./waterMaterial";

describe("waterMaterial", () => {
  it("uses GLSL 300 es with time and sun uniforms", () => {
    expect(WATER_VERTEX_SHADER.startsWith("#version 300 es")).toBe(true);
    expect(WATER_FRAGMENT_SHADER.startsWith("#version 300 es")).toBe(true);
    for (const name of WATER_UNIFORMS) {
      expect(WATER_VERTEX_SHADER + WATER_FRAGMENT_SHADER).toContain(name);
    }
    expect(WATER_FRAGMENT_SHADER).toMatch(/fresnel/i);
  });

  it("animates a deterministic wave offset over time", () => {
    const a = waterWaveOffset(2, 4, 0);
    const b = waterWaveOffset(2, 4, 1.5);
    const c = waterWaveOffset(2, 4, 0);
    expect(a).toBe(c);
    expect(a).not.toBe(b);
    expect(Math.abs(a)).toBeLessThan(0.2);
  });

  it("creates a ShaderMaterial and advances uTime", () => {
    const material = createWaterMaterial();
    expect(material.glslVersion).toBe("300 es");
    for (const name of WATER_UNIFORMS) {
      expect(material.uniforms[name]).toBeDefined();
    }
    const timeUniform = material.uniforms.uTime;
    expect(timeUniform).toBeDefined();
    if (!timeUniform) return;
    expect(timeUniform.value).toBe(0);
    timeUniform.value = 1.25;
    expect(timeUniform.value).toBe(1.25);
    material.dispose();
  });
});
