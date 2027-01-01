import { Color, GLSL3, ShaderMaterial, Vector3 } from "three";
import { atmosphereUniforms, FOG_FRAGMENT, FOG_VERTEX } from "./atmosphereUniforms";

export const WATER_UNIFORMS = ["uTime", "uSunDirection", "uDeepColor", "uShallowColor"] as const;

export const WATER_VERTEX_SHADER = `#version 300 es
uniform float uTime;
out vec3 vWorldPos;
out vec3 vNormal;
${FOG_VERTEX.declare}
void main() {
  vec3 pos = position;
  float wave = sin(pos.x * 0.55 + uTime * 1.4) * 0.045 + cos(pos.y * 0.7 + uTime * 1.1) * 0.03;
  pos.z += wave;
  vec4 world = modelMatrix * vec4(pos, 1.0);
  vWorldPos = world.xyz;
  vNormal = normalize(mat3(modelMatrix) * vec3(-0.55 * 0.045 * cos(pos.x * 0.55 + uTime * 1.4), 1.0, 0.0));
  gl_Position = projectionMatrix * viewMatrix * world;
  ${FOG_VERTEX.apply}
}
`;

export const WATER_FRAGMENT_SHADER = `#version 300 es
precision highp float;
in vec3 vWorldPos;
in vec3 vNormal;
uniform float uTime;
uniform vec3 uSunDirection;
uniform vec3 uDeepColor;
uniform vec3 uShallowColor;
${FOG_FRAGMENT.declare}
out highp vec4 fragColor;
void main() {
  vec3 n = normalize(vNormal);
  float ndotl = max(dot(n, normalize(uSunDirection)), 0.0);
  float fresnel = pow(1.0 - max(n.y, 0.0), 2.2);
  float ripple = 0.5 + 0.5 * sin(vWorldPos.x * 1.8 + vWorldPos.z * 1.3 + uTime * 2.0);
  vec3 albedo = mix(uDeepColor, uShallowColor, ripple * 0.45 + fresnel * 0.35);
  vec3 lit = albedo * (0.38 + ndotl * 0.7) + vec3(0.55, 0.7, 0.8) * fresnel * 0.25;
  fragColor = vec4(${FOG_FRAGMENT.apply("lit * uTint")}, 0.88);
}
`;

function stripVersion(source: string): string {
  return source.replace(/^#version[^\n]*\n/, "");
}

export function waterWaveOffset(x: number, z: number, time: number): number {
  return Math.sin(x * 0.55 + time * 1.4) * 0.045 + Math.cos(z * 0.7 + time * 1.1) * 0.03;
}

export function createWaterMaterial(): ShaderMaterial {
  return new ShaderMaterial({
    glslVersion: GLSL3,
    uniforms: {
      uTime: { value: 0 },
      uSunDirection: { value: new Vector3(0.45, 0.85, 0.25).normalize() },
      uDeepColor: { value: new Color("#1d4f6e") },
      uShallowColor: { value: new Color("#4aa3c0") },
      ...atmosphereUniforms(),
    },
    fog: true,
    vertexShader: stripVersion(WATER_VERTEX_SHADER),
    fragmentShader: stripVersion(WATER_FRAGMENT_SHADER),
    transparent: true,
  });
}
