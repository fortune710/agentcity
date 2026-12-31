import { describe, expect, it } from "vitest";
import { selectKit } from "../buildingKit";
import { paletteFor } from "../palettes";
import { shouldUseDistrictLOD, DISTRICT_LOD_DISTANCE } from "../districtLOD";
import { buildRoadGraph } from "../roadGraph";
import { lotScenery, outerWater } from "../scenery";
import { facadeParamsFromKit } from "../facadeShader";
import { buildCitySceneModel, DEMO_CITY_SNAPSHOT } from "../webgl2/sceneModel";
import { SCENE_GEOMETRY_API, type RendererBackend } from "./types";

describe("renderer parity", () => {
  it("exposes the shared renderer backend union and geometry API", () => {
    const backends: RendererBackend[] = ["webgpu", "webgl2"];
    expect(backends).toContain("webgl2");
    expect(SCENE_GEOMETRY_API).toEqual([
      "buildingKit",
      "palettes",
      "facadeShader",
      "districtLOD",
      "roadGraph",
      "scenery",
      "ambientTraffic",
    ]);
  });

  it("builds WebGL2 scene geometry from the same kit, roads, parks, and water as WebGPU", () => {
    const model = buildCitySceneModel(DEMO_CITY_SNAPSHOT);
    expect(model.buildings.length).toBeGreaterThan(0);
    const first = model.buildings[0];
    expect(first).toBeDefined();
    if (!first) return;
    const kit = selectKit(first.id, first.tier, first.loc);
    expect(first.kit).toEqual(kit);
    expect(first.palette).toEqual(paletteFor(first.language));
    expect(first.facade).toEqual(
      facadeParamsFromKit(first.loc, first.palette.facade, first.palette.accent, kit.windowRhythm),
    );
    expect(model.districts.length).toBeGreaterThan(0);
    const roadWidth = DEMO_CITY_SNAPSHOT.grid?.roadWidth ?? 1.4;
    expect(model.roads).toEqual(buildRoadGraph(model.districts, Math.min(1.6, roadWidth)));
    expect(model.water).toEqual(outerWater(model.districts));
    expect(model.sidewalks.length).toBeGreaterThan(0);
    expect(shouldUseDistrictLOD(DISTRICT_LOD_DISTANCE)).toBe(true);
    const park = model.lots[0];
    const cityId = DEMO_CITY_SNAPSHOT.cityId ?? "cty_demo";
    expect(park).toBeDefined();
    if (!park) return;
    expect(park.kind).toBe(lotScenery(cityId, { x: park.x, z: park.z }, park.empty));
  });
});
