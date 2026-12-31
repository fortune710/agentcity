import { describe, expect, it } from "vitest";
import {
  CONTACT_SHADOW_FRAGMENT,
  CONTACT_SHADOW_VERTEX,
  contactDecalForBuilding,
  creviceDarkening,
  createContactShadowMaterial,
} from "./contactShadows";

describe("contactShadows", () => {
  it("places a grounded contact-shadow decal under the building footprint", () => {
    const decal = contactDecalForBuilding({ x: 4, z: 6, w: 3, d: 2, height: 8 });
    expect(decal.x).toBeCloseTo(4 + 3 / 2);
    expect(decal.z).toBeCloseTo(6 + 2 / 2);
    expect(decal.w).toBeGreaterThan(3);
    expect(decal.d).toBeGreaterThan(2);
    expect(decal.opacity).toBeGreaterThan(0.2);
    expect(decal.opacity).toBeLessThanOrEqual(0.7);
    const taller = contactDecalForBuilding({ x: 4, z: 6, w: 3, d: 2, height: 20 });
    expect(taller.opacity).toBeGreaterThanOrEqual(decal.opacity);
  });

  it("darkens facade corners and vertical creases more than upward faces", () => {
    const roof = creviceDarkening(0, 1, 0);
    const wall = creviceDarkening(1, 0, 0);
    const corner = creviceDarkening(0.7, 0.05, 0.7);
    expect(roof).toBeLessThan(wall);
    expect(corner).toBeGreaterThan(roof);
    expect(wall).toBeGreaterThan(0.1);
    expect(wall).toBeLessThan(0.45);
  });

  it("builds a GLSL 300 es contact-shadow material", () => {
    expect(CONTACT_SHADOW_VERTEX.startsWith("#version 300 es")).toBe(true);
    expect(CONTACT_SHADOW_FRAGMENT.startsWith("#version 300 es")).toBe(true);
    expect(CONTACT_SHADOW_FRAGMENT).toMatch(/uOpacity/);
    const material = createContactShadowMaterial();
    expect(material.glslVersion).toBe("300 es");
    expect(material.transparent).toBe(true);
    expect(material.depthWrite).toBe(false);
    material.dispose();
  });
});
