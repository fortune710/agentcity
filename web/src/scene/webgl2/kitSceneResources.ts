import { BoxGeometry, ConeGeometry, MeshStandardMaterial, type Material } from "three";
import type { BuildingPartInstance, PartKind } from "../buildingParts";
import { createFacadeMaterial } from "./facadeMaterial";

const FACADE_PARTS: ReadonlySet<PartKind> = new Set(["story", "shopfront"]);

export interface FallbackBuildingResources {
  geometry: BoxGeometry;
  material: Material;
}

export interface KitPartResources {
  boxGeo: BoxGeometry;
  coneGeo: ConeGeometry;
  facadeMat: Material;
  stdMat: MeshStandardMaterial;
  geometry: BoxGeometry | ConeGeometry;
  material: Material;
  useFacade: boolean;
}

/** Allocate fallback box resources only when the modular kit is inactive. */
export function createFallbackBuildingResources(useKit: boolean): FallbackBuildingResources | null {
  if (useKit) return null;
  return {
    geometry: new BoxGeometry(1, 1, 1),
    material: createFacadeMaterial(),
  };
}

export function createKitPartResources(kind: PartKind): KitPartResources {
  const boxGeo = new BoxGeometry(1, 1, 1);
  const coneGeo = new ConeGeometry(0.55, 1, 8);
  const facadeMat = createFacadeMaterial();
  const stdMat = new MeshStandardMaterial({ color: "#ffffff", vertexColors: false });
  const useFacade = FACADE_PARTS.has(kind);
  return {
    boxGeo,
    coneGeo,
    facadeMat,
    stdMat,
    geometry: kind === "water_tower" ? coneGeo : boxGeo,
    material: useFacade ? facadeMat : stdMat,
    useFacade,
  };
}

/** Dispose every geometry and material created for a kit part mesh. */
export function disposeKitPartResources(resources: KitPartResources): void {
  resources.boxGeo.dispose();
  resources.coneGeo.dispose();
  resources.facadeMat.dispose();
  resources.stdMat.dispose();
}

/** Every kit part is pickable so roofs, plinths, and penthouses open the building. */
export function kitPartPickIds(_kind: PartKind, parts: BuildingPartInstance[]): string[] {
  return parts.map((p) => p.buildingId);
}
