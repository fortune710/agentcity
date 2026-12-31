import { BoxGeometry, ConeGeometry, MeshStandardMaterial } from "three";
import { describe, expect, it, vi } from "vitest";
import type { BuildingPartInstance } from "../buildingParts";
import {
  createFallbackBuildingResources,
  createKitPartResources,
  disposeKitPartResources,
  kitPartPickIds,
} from "./kitSceneResources";

function part(kind: BuildingPartInstance["kind"], buildingId: string): BuildingPartInstance {
  return {
    kind,
    buildingId,
    x: 0,
    y: 0,
    z: 0,
    sx: 1,
    sy: 1,
    sz: 1,
    rotY: 0,
    color: "#fff",
    accent: "#000",
    floors: 1,
    rhythm: 1,
  };
}

describe("kitSceneResources", () => {
  it("skips fallback building GPU resources while kit mode is active", () => {
    expect(createFallbackBuildingResources(true)).toBeNull();
    const fallback = createFallbackBuildingResources(false);
    expect(fallback).not.toBeNull();
    fallback?.geometry.dispose();
    fallback?.material.dispose();
  });

  it("disposes every geometry and material a kit part mesh creates", () => {
    const resources = createKitPartResources("plinth");
    const spies = [
      vi.spyOn(resources.boxGeo, "dispose"),
      vi.spyOn(resources.coneGeo, "dispose"),
      vi.spyOn(resources.facadeMat, "dispose"),
      vi.spyOn(resources.stdMat, "dispose"),
    ];
    disposeKitPartResources(resources);
    for (const spy of spies) {
      expect(spy).toHaveBeenCalledTimes(1);
    }
    expect(resources.boxGeo).toBeInstanceOf(BoxGeometry);
    expect(resources.coneGeo).toBeInstanceOf(ConeGeometry);
    expect(resources.stdMat).toBeInstanceOf(MeshStandardMaterial);
  });

  it("attaches pick ids to plinth, roof, and penthouse kit parts", () => {
    expect(kitPartPickIds("plinth", [part("plinth", "b_a")])).toEqual(["b_a"]);
    expect(kitPartPickIds("roof_flat", [part("roof_flat", "b_b")])).toEqual(["b_b"]);
    expect(kitPartPickIds("penthouse", [part("penthouse", "b_c")])).toEqual(["b_c"]);
    expect(kitPartPickIds("story", [part("story", "b_d")])).toEqual(["b_d"]);
  });
});
