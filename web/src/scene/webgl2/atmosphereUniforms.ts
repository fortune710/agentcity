import { Color } from "three";

// Shared value objects: one write re-tints every custom material.
export const SHARED_TINT = { value: new Color(1, 1, 1) };
export const SHARED_SHADE = { value: 1 };

export function atmosphereUniforms() {
  return {
    uTint: SHARED_TINT,
    // Filled in by three.js from scene.fog.
    fogColor: { value: new Color() },
    fogNear: { value: 1 },
    fogFar: { value: 2000 },
  };
}

export const FOG_VERTEX = {
  declare: "out float vFogDepth;",
  apply: "vFogDepth = -(viewMatrix * world).z;",
};

export const FOG_FRAGMENT = {
  declare: [
    "uniform vec3 uTint;",
    "uniform vec3 fogColor;",
    "uniform float fogNear;",
    "uniform float fogFar;",
    "in float vFogDepth;",
  ].join("\n"),
  apply: (color: string) => `mix(${color}, fogColor, smoothstep(fogNear, fogFar, vFogDepth))`,
};
