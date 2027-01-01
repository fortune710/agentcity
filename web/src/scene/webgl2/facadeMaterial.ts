import { Color, GLSL3, ShaderMaterial, Vector3 } from "three";
import { atmosphereUniforms, FOG_FRAGMENT, FOG_VERTEX } from "./atmosphereUniforms";

export const FACADE_UNIFORMS = ["uSunDirection", "uAmbient"] as const;
export const FACADE_INSTANCE_ATTRIBUTES = [
  "instanceTint",
  "instanceAccent",
  "instanceFloors",
  "instanceRhythm",
] as const;

export const FACADE_VERTEX_SHADER = `#version 300 es
in vec3 instanceTint;
in vec3 instanceAccent;
in float instanceFloors;
in float instanceRhythm;
out vec3 vTint;
out vec3 vAccent;
out float vFloors;
out float vRhythm;
out vec3 vNormal;
out vec3 vWorldPos;
${FOG_VERTEX.declare}
void main() {
  vTint = instanceTint;
  vAccent = instanceAccent;
  vFloors = instanceFloors;
  vRhythm = instanceRhythm;
  vec4 world = modelMatrix * instanceMatrix * vec4(position, 1.0);
  vWorldPos = world.xyz;
  vNormal = normalize(mat3(modelMatrix) * mat3(instanceMatrix) * normal);
  gl_Position = projectionMatrix * viewMatrix * world;
  ${FOG_VERTEX.apply}
}
`;

export const FACADE_FRAGMENT_SHADER = `#version 300 es
precision highp float;
in vec3 vTint;
in vec3 vAccent;
in float vFloors;
in float vRhythm;
in vec3 vNormal;
in vec3 vWorldPos;
uniform vec3 uSunDirection;
uniform float uAmbient;
${FOG_FRAGMENT.declare}
out highp vec4 fragColor;
void main() {
  float floors = max(vFloors, 1.0);
  float rhythm = max(vRhythm, 0.15);
  float fy = fract(vWorldPos.y * 0.45);
  float floorLine = step(0.92, fy);
  float wx = fract((vWorldPos.x + vWorldPos.z) * rhythm * 2.4);
  float wy = fract(vWorldPos.y * floors * 0.18);
  float windowMask = step(0.22, wx) * step(wx, 0.78) * step(0.28, wy) * step(wy, 0.82);
  float spandrel = 1.0 - windowMask;
  vec3 wall = mix(vTint, vAccent, 0.12);
  vec3 glass = mix(vAccent, vec3(0.08, 0.12, 0.18), 0.55);
  vec3 albedo = mix(glass, wall, spandrel);
  albedo = mix(albedo, vAccent, floorLine * 0.35);
  float ndotl = max(dot(normalize(vNormal), normalize(uSunDirection)), 0.0);
  float wallness = 1.0 - abs(vNormal.y);
  float corner = min(abs(vNormal.x), abs(vNormal.z)) * wallness;
  float crevice = pow(wallness, 2.0) * 0.22 + corner * 0.2;
  float crease = crevice;
  vec3 lit = albedo * (uAmbient + ndotl * 0.85) * (1.0 - crease);
  fragColor = vec4(${FOG_FRAGMENT.apply("lit * uTint")}, 1.0);
}
`;

/** Returns macro names that are referenced but never defined. */
export function undefinedShaderMacros(source: string): string[] {
  const defined = new Set<string>();
  const referenced = new Set<string>();
  for (const line of source.split("\n")) {
    const trimmed = line.trim();
    const define = /^#define\s+([A-Za-z_][A-Za-z0-9_]*)/.exec(trimmed);
    if (define?.[1]) defined.add(define[1]);
    const ifdef = /^#(?:ifdef|ifndef)\s+([A-Za-z_][A-Za-z0-9_]*)/.exec(trimmed);
    if (ifdef?.[1]) referenced.add(ifdef[1]);
    const ifDefined = /^#if\s+defined\s*\(\s*([A-Za-z_][A-Za-z0-9_]*)\s*\)/.exec(trimmed);
    if (ifDefined?.[1]) referenced.add(ifDefined[1]);
  }
  return [...referenced].filter((name) => !defined.has(name)).sort();
}

function stripVersion(source: string): string {
  return source.replace(/^#version[^\n]*\n/, "");
}

export function createFacadeMaterial(): ShaderMaterial {
  return new ShaderMaterial({
    glslVersion: GLSL3,
    uniforms: {
      uSunDirection: { value: new Vector3(0.45, 0.85, 0.25).normalize() },
      uAmbient: { value: 0.42 },
      ...atmosphereUniforms(),
    },
    fog: true,
    vertexShader: stripVersion(FACADE_VERTEX_SHADER),
    fragmentShader: stripVersion(FACADE_FRAGMENT_SHADER),
  });
}

export function hexToRgb(hex: string): [number, number, number] {
  const color = new Color(hex);
  return [color.r, color.g, color.b];
}
