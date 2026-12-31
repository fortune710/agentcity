import { describe, expect, it } from "vitest";
import {
  FACADE_FRAGMENT_SHADER,
  FACADE_VERTEX_SHADER,
  FACADE_INSTANCE_ATTRIBUTES,
  FACADE_UNIFORMS,
  createFacadeMaterial,
  undefinedShaderMacros,
} from "./facadeMaterial";

describe("facadeMaterial", () => {
  it("uses GLSL 300 es with required uniforms and per-instance attributes", () => {
    expect(FACADE_VERTEX_SHADER.startsWith("#version 300 es")).toBe(true);
    expect(FACADE_FRAGMENT_SHADER.startsWith("#version 300 es")).toBe(true);
    for (const name of FACADE_UNIFORMS) {
      expect(FACADE_VERTEX_SHADER + FACADE_FRAGMENT_SHADER).toContain(name);
    }
    for (const name of FACADE_INSTANCE_ATTRIBUTES) {
      expect(FACADE_VERTEX_SHADER).toContain(name);
    }
    expect(FACADE_FRAGMENT_SHADER).toMatch(/window/i);
    expect(FACADE_FRAGMENT_SHADER).toMatch(/floor/i);
    expect(FACADE_FRAGMENT_SHADER).toMatch(/spandrel/i);
    expect(FACADE_FRAGMENT_SHADER).toMatch(/tint/i);
    expect(FACADE_FRAGMENT_SHADER).toMatch(/crevice|crease/i);
    expect(FACADE_FRAGMENT_SHADER.match(/\bfloat wall\b/g) ?? []).toHaveLength(0);
  });

  it("declares every shader macro it references", () => {
    expect(undefinedShaderMacros(FACADE_VERTEX_SHADER)).toEqual([]);
    expect(undefinedShaderMacros(FACADE_FRAGMENT_SHADER)).toEqual([]);
  });

  it("builds a ShaderMaterial with GLSL3 and the facade uniforms", () => {
    const material = createFacadeMaterial();
    expect(material.glslVersion).toBe("300 es");
    for (const name of FACADE_UNIFORMS) {
      expect(material.uniforms[name]).toBeDefined();
    }
    material.dispose();
  });
});
