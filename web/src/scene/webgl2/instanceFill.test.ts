import { describe, expect, it } from "vitest";
import { BoxGeometry, Color, InstancedMesh, MeshStandardMaterial } from "three";
import { createBenchmarkSnapshot } from "./benchmarkFixture";
import { cityDrawCallEstimate } from "./instanceFill";
import { buildCitySceneModel } from "./sceneModel";
import {
  cityExtent,
  cityViewFromCamera,
  fillBuildingMatrices,
  fillLotMatrices,
  fillMassingMatrices,
  fillRoadMatrices,
  fillTreeMatrices,
  fillWaterMatrices,
  shouldSkipBuildingMatrixFill,
} from "./instanceFill";
import { MAX_DRAW_CALLS } from "./perfBudget";

describe("instanceFill", () => {
  it("writes one matrix per building and road edge", () => {
    const model = buildCitySceneModel(createBenchmarkSnapshot(40));
    const mesh = new InstancedMesh(new BoxGeometry(1, 1, 1), new MeshStandardMaterial(), 64);
    fillBuildingMatrices(mesh, model.buildings, null);
    expect(mesh.count).toBe(model.buildings.length);
    fillRoadMatrices(mesh, model.roads);
    expect(mesh.count).toBe(model.roads.edges.length);
    mesh.geometry.dispose();
  });

  it("fills lot, tree, water, and massing instance batches", () => {
    const model = buildCitySceneModel(createBenchmarkSnapshot(40));
    const mesh = new InstancedMesh(new BoxGeometry(1, 1, 1), new MeshStandardMaterial(), 128);
    fillLotMatrices(mesh, model.lots);
    expect(mesh.count).toBe(model.lots.length);
    const trees = fillTreeMatrices(mesh, model.lots);
    expect(trees).toBeGreaterThanOrEqual(0);
    fillWaterMatrices(mesh, model.water);
    expect(mesh.count).toBe(model.water.length);
    fillMassingMatrices(mesh, model);
    expect(mesh.count).toBe(model.massing.length);
    expect(mesh.instanceColor).toBeTruthy();
    const firstMass = model.massing[0];
    expect(firstMass).toBeDefined();
    if (firstMass && mesh.instanceColor) {
      const expected = new Color(firstMass.color);
      expect(mesh.instanceColor.getX(0)).toBeCloseTo(expected.r, 5);
    }
    const view = cityViewFromCamera(10, 10, 5);
    expect(view.minX).toBe(5);
    expect(cityExtent(model).span).toBeGreaterThan(16);
    mesh.geometry.dispose();
  });

  it("keeps the 5,000-building fixture within the draw-call budget", () => {
    const model = buildCitySceneModel(createBenchmarkSnapshot());
    const draws = cityDrawCallEstimate(model);
    expect(draws).toBeLessThanOrEqual(MAX_DRAW_CALLS);
    expect(draws).toBeGreaterThan(1);
  });

  it("counts instanced contact shadows as one batch instead of one draw per building", () => {
    const model = buildCitySceneModel(createBenchmarkSnapshot());
    expect(cityDrawCallEstimate(model)).toBeLessThan(40);
    expect(cityDrawCallEstimate(model)).toBeLessThan(model.buildings.length);
  });

  it("includes instanced contact shadows in the 5k city draw-call estimate", () => {
    const model = buildCitySceneModel(createBenchmarkSnapshot());
    const draws = cityDrawCallEstimate(model);
    expect(model.buildings.length).toBe(5000);
    expect(draws).toBeGreaterThan(1);
    expect(draws).toBeLessThanOrEqual(MAX_DRAW_CALLS);
    const withoutShadows = cityDrawCallEstimate(model, { contactShadows: false });
    expect(draws).toBe(withoutShadows + 1);
  });

  it("refreshes bounding spheres and lot colors after same-count layout moves", () => {
    const model = buildCitySceneModel(createBenchmarkSnapshot(40));
    const mesh = new InstancedMesh(new BoxGeometry(1, 1, 1), new MeshStandardMaterial(), 128);
    fillLotMatrices(mesh, model.lots);
    const before = mesh.boundingSphere?.center.x ?? 0;
    const moved = model.lots.map((lot) => ({ ...lot, x: lot.x + 80 }));
    fillLotMatrices(mesh, moved);
    expect(mesh.boundingSphere?.center.x ?? 0).toBeGreaterThan(before + 40);
    const plaza = moved.findIndex((lot) => lot.kind === "plaza");
    if (plaza >= 0 && mesh.instanceColor) {
      // plaza tint #d6d3d1 — keep a soft lower bound for color-space variance
      expect(mesh.instanceColor.getX(plaza)).toBeGreaterThan(0.65);
    }
    mesh.geometry.dispose();
  });

  it("skips benchmark building-matrix refills when buildings and camera are unchanged", () => {
    expect(
      shouldSkipBuildingMatrixFill({
        keepAll: true,
        buildingsUnchanged: true,
        cameraUnchanged: true,
        alreadyFilled: true,
      }),
    ).toBe(true);
    expect(
      shouldSkipBuildingMatrixFill({
        keepAll: true,
        buildingsUnchanged: false,
        cameraUnchanged: true,
        alreadyFilled: true,
      }),
    ).toBe(false);
    expect(
      shouldSkipBuildingMatrixFill({
        keepAll: false,
        buildingsUnchanged: true,
        cameraUnchanged: true,
        alreadyFilled: true,
      }),
    ).toBe(false);
    expect(
      shouldSkipBuildingMatrixFill({
        keepAll: true,
        buildingsUnchanged: true,
        cameraUnchanged: true,
        alreadyFilled: false,
      }),
    ).toBe(false);
  });
});
