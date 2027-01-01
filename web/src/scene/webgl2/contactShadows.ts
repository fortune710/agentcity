import { GLSL3, Matrix4, Quaternion, ShaderMaterial, Vector3, type InstancedMesh } from "three";
import { SHARED_SHADE } from "./atmosphereUniforms";

export const CONTACT_SHADOW_VERTEX = `#version 300 es
out vec2 vUv;
void main() {
  vUv = uv;
#ifdef USE_INSTANCING
  gl_Position = projectionMatrix * modelViewMatrix * instanceMatrix * vec4(position, 1.0);
#else
  gl_Position = projectionMatrix * modelViewMatrix * vec4(position, 1.0);
#endif
}
`;

export const CONTACT_SHADOW_FRAGMENT = `#version 300 es
precision highp float;
in vec2 vUv;
uniform float uOpacity;
uniform float uShade;
out highp vec4 fragColor;
void main() {
  vec2 p = vUv * 2.0 - 1.0;
  float r = dot(p, p);
  float falloff = smoothstep(1.0, 0.15, r);
  fragColor = vec4(0.02, 0.03, 0.04, falloff * uOpacity * uShade);
}
`;

export interface ContactDecal {
  x: number;
  z: number;
  w: number;
  d: number;
  opacity: number;
}

export interface ContactBuilding {
  x: number;
  z: number;
  w: number;
  d: number;
  height: number;
}

function stripVersion(source: string): string {
  return source.replace(/^#version[^\n]*\n/, "");
}

export function contactDecalForBuilding(building: ContactBuilding): ContactDecal {
  const pad = 0.35 + Math.min(building.height, 20) * 0.02;
  const opacity = Math.min(0.7, 0.28 + building.height * 0.018);
  return {
    x: building.x + building.w / 2,
    z: building.z + building.d / 2,
    w: building.w + pad * 2,
    d: building.d + pad * 2,
    opacity,
  };
}

/** Procedural AO stand-in: vertical walls and corners darken more than roofs. */
export function creviceDarkening(nx: number, ny: number, nz: number): number {
  const up = Math.abs(ny);
  const wall = 1 - up;
  const corner = Math.min(Math.abs(nx), Math.abs(nz)) * wall;
  return Math.min(0.42, wall * 0.22 + corner * 0.2);
}

export function createContactShadowMaterial(opacity = 0.45): ShaderMaterial {
  return new ShaderMaterial({
    glslVersion: GLSL3,
    uniforms: {
      uOpacity: { value: opacity },
      uShade: SHARED_SHADE,
    },
    vertexShader: stripVersion(CONTACT_SHADOW_VERTEX),
    fragmentShader: stripVersion(CONTACT_SHADOW_FRAGMENT),
    transparent: true,
    depthWrite: false,
  });
}

const contactDummy = new Matrix4();
const contactPos = new Vector3();
const contactQuat = new Quaternion();
const contactScale = new Vector3();
const contactXAxis = new Vector3(1, 0, 0);

/** Writes one grounded decal matrix per building into a single InstancedMesh. */
export function fillContactShadowMatrices(mesh: InstancedMesh, buildings: ContactBuilding[]): void {
  contactQuat.setFromAxisAngle(contactXAxis, -Math.PI / 2);
  for (let i = 0; i < buildings.length; i++) {
    const building = buildings[i];
    if (!building) continue;
    const decal = contactDecalForBuilding(building);
    contactPos.set(decal.x, 0.035, decal.z);
    contactScale.set(decal.w, decal.d, 1);
    contactDummy.compose(contactPos, contactQuat, contactScale);
    mesh.setMatrixAt(i, contactDummy);
  }
  mesh.count = buildings.length;
  mesh.instanceMatrix.needsUpdate = true;
  mesh.computeBoundingSphere();
}
