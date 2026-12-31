import { describe, expect, it } from "vitest";
import { BoxGeometry, InstancedMesh, MeshStandardMaterial } from "three";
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
    const view = cityViewFromCamera(10, 10, 5);
    expect(view.minX).toBe(5);
    expect(cityExtent(model).span).toBeGreaterThan(16);
    mesh.geometry.dispose();
  });

  it("keeps the 5,000-building fixture within the draw-call budget", () => {
    const model = buildCitySceneModel(createBenchmarkSnapshot());
    expect(cityDrawCallEstimate(model)).toBeLessThanOrEqual(MAX_DRAW_CALLS);
  });
});
