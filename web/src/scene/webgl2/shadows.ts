import { PCFSoftShadowMap, type ShadowMapType } from "three";

// Design Plan §4.8 names PCFSoftShadowMap. three r186 remaps it to PCFShadowMap.
// eslint-disable-next-line @typescript-eslint/no-deprecated -- Phase 2 parity contract
export const WEBGL2_SHADOW_MAP_TYPE: ShadowMapType = PCFSoftShadowMap;
export const DEFAULT_SHADOW_MAP_SIZE = 2048;
export const REDUCED_SHADOW_MAP_SIZE = 1024;

export interface CityShadowBounds {
  minX: number;
  maxX: number;
  minZ: number;
  maxZ: number;
  maxHeight: number;
}

export interface ShadowFrustum {
  left: number;
  right: number;
  top: number;
  bottom: number;
  near: number;
  far: number;
}

export interface ShadowMapLike {
  enabled: boolean;
  type: number;
}

export interface ShadowLightLike {
  castShadow: boolean;
  shadow: {
    mapSize: { width: number; height: number; set: (w: number, h: number) => void };
    map?: { dispose: () => void } | null;
    camera: {
      left: number;
      right: number;
      top: number;
      bottom: number;
      near: number;
      far: number;
      updateProjectionMatrix: () => void;
    };
    bias: number;
    normalBias: number;
  };
}

export function shadowMapSizeForEffects(reducedEffects: boolean): number {
  return reducedEffects ? REDUCED_SHADOW_MAP_SIZE : DEFAULT_SHADOW_MAP_SIZE;
}

export function fitSunShadowFrustum(bounds: CityShadowBounds, padding = 8): ShadowFrustum {
  const width = Math.max(bounds.maxX - bounds.minX, 1);
  const depth = Math.max(bounds.maxZ - bounds.minZ, 1);
  const half = Math.max(width, depth) / 2 + padding;
  const cx = (bounds.minX + bounds.maxX) / 2;
  const cz = (bounds.minZ + bounds.maxZ) / 2;
  return {
    left: cx - half - padding,
    right: cx + half + padding,
    bottom: cz - half - padding,
    top: cz + half + padding,
    near: 1,
    far: Math.max(180, bounds.maxHeight + 140),
  };
}

export function configureSunShadows(
  gl: { shadowMap: ShadowMapLike },
  light: ShadowLightLike,
  bounds: CityShadowBounds,
  reducedEffects = false,
  shadowMapSize?: number,
): void {
  const frustum = fitSunShadowFrustum(bounds);
  const size = shadowMapSize ?? shadowMapSizeForEffects(reducedEffects);
  gl.shadowMap.enabled = true;
  gl.shadowMap.type = WEBGL2_SHADOW_MAP_TYPE;
  light.castShadow = true;
  if (light.shadow.mapSize.width !== size || light.shadow.mapSize.height !== size) {
    light.shadow.map?.dispose();
    light.shadow.map = null;
  }
  light.shadow.mapSize.set(size, size);
  light.shadow.camera.left = frustum.left;
  light.shadow.camera.right = frustum.right;
  light.shadow.camera.top = frustum.top;
  light.shadow.camera.bottom = frustum.bottom;
  light.shadow.camera.near = frustum.near;
  light.shadow.camera.far = frustum.far;
  light.shadow.camera.updateProjectionMatrix();
  light.shadow.bias = -0.0008;
  light.shadow.normalBias = 0.04;
}

export function cityShadowBounds(
  buildings: { x: number; z: number; w: number; d: number; height: number }[],
): CityShadowBounds {
  if (!buildings.length) {
    return { minX: 0, maxX: 32, minZ: 0, maxZ: 24, maxHeight: 8 };
  }
  let minX = Infinity;
  let minZ = Infinity;
  let maxX = -Infinity;
  let maxZ = -Infinity;
  let maxHeight = 0;
  for (const b of buildings) {
    minX = Math.min(minX, b.x);
    minZ = Math.min(minZ, b.z);
    maxX = Math.max(maxX, b.x + b.w);
    maxZ = Math.max(maxZ, b.z + b.d);
    maxHeight = Math.max(maxHeight, b.height);
  }
  return { minX, maxX, minZ, maxZ, maxHeight };
}
