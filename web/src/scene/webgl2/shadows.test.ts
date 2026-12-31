import { PCFSoftShadowMap } from "three";
import { describe, expect, it } from "vitest";
import { settingsForTier } from "./perfBudget";
import {
  DEFAULT_SHADOW_MAP_SIZE,
  WEBGL2_SHADOW_MAP_TYPE,
  configureSunShadows,
  fitSunShadowFrustum,
  shadowMapSizeForEffects,
} from "./shadows";

describe("shadows", () => {
  it("selects PCFSoftShadowMap for WebGL 2.0 sun shadows", () => {
    // eslint-disable-next-line @typescript-eslint/no-deprecated -- Phase 2 parity contract
    expect(WEBGL2_SHADOW_MAP_TYPE).toBe(PCFSoftShadowMap);
    expect(DEFAULT_SHADOW_MAP_SIZE).toBeGreaterThanOrEqual(1024);
    expect(shadowMapSizeForEffects(false)).toBe(DEFAULT_SHADOW_MAP_SIZE);
    expect(shadowMapSizeForEffects(true)).toBeLessThan(DEFAULT_SHADOW_MAP_SIZE);
  });

  it("fits the directional shadow frustum around the city bounds with padding", () => {
    const frustum = fitSunShadowFrustum({
      minX: 0,
      maxX: 52,
      minZ: 0,
      maxZ: 18,
      maxHeight: 24,
    });
    expect(frustum.left).toBeLessThan(0);
    expect(frustum.right).toBeGreaterThan(52);
    expect(frustum.bottom).toBeLessThan(0);
    expect(frustum.top).toBeGreaterThan(18);
    expect(frustum.near).toBeGreaterThan(0);
    expect(frustum.far).toBeGreaterThan(frustum.near + 24);
    expect(frustum.right - frustum.left).toBeGreaterThan(52);
    expect(frustum.top - frustum.bottom).toBeGreaterThan(18);
  });

  it("configures a directional light for soft shadows and a fitted frustum", () => {
    const shadow = {
      mapSize: {
        width: 0,
        height: 0,
        set(w: number, h: number) {
          this.width = w;
          this.height = h;
        },
      },
      camera: {
        left: 0,
        right: 0,
        top: 0,
        bottom: 0,
        near: 0,
        far: 0,
        updateProjectionMatrix() {
          return undefined;
        },
      },
      bias: 0,
      normalBias: 0,
    };
    const light = { castShadow: false, shadow };
    const gl = { shadowMap: { enabled: false, type: 0 } };
    configureSunShadows(gl, light, {
      minX: 0,
      maxX: 40,
      minZ: 0,
      maxZ: 20,
      maxHeight: 16,
    });
    expect(gl.shadowMap.enabled).toBe(true);
    // eslint-disable-next-line @typescript-eslint/no-deprecated -- Phase 2 parity contract
    expect(gl.shadowMap.type).toBe(PCFSoftShadowMap);
    expect(light.castShadow).toBe(true);
    expect(shadow.mapSize.width).toBe(DEFAULT_SHADOW_MAP_SIZE);
    expect(shadow.camera.right).toBeGreaterThan(40);
    expect(shadow.bias).toBeLessThan(0);
  });

  it("applies the quality-tier shadow map size and drops a stale map", () => {
    const disposed = { count: 0 };
    const shadow = {
      mapSize: {
        width: 2048,
        height: 2048,
        set(w: number, h: number) {
          this.width = w;
          this.height = h;
        },
      },
      map: {
        dispose() {
          disposed.count += 1;
        },
      },
      camera: {
        left: 0,
        right: 0,
        top: 0,
        bottom: 0,
        near: 0,
        far: 0,
        updateProjectionMatrix() {
          return undefined;
        },
      },
      bias: 0,
      normalBias: 0,
    };
    const light = { castShadow: false, shadow };
    const gl = { shadowMap: { enabled: false, type: 0 } };
    configureSunShadows(
      gl,
      light,
      { minX: 0, maxX: 40, minZ: 0, maxZ: 20, maxHeight: 16 },
      false,
      512,
    );
    expect(shadow.mapSize.width).toBe(512);
    expect(shadow.mapSize.height).toBe(512);
    expect(disposed.count).toBe(1);
    expect(shadow.map).toBeNull();
    expect(settingsForTier("high").shadowMapSize).toBe(2048);
    expect(settingsForTier("medium").shadowMapSize).toBe(1024);
    expect(settingsForTier("low").shadowMapSize).toBe(512);
  });
});
