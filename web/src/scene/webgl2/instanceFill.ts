import { Color, Matrix4, Quaternion, Vector3, type InstancedMesh } from "three";
import type { BuildingPartInstance } from "../buildingParts";
import type { RoadGraph } from "../roadGraph";
import type { CitySceneModel, SceneBuilding, SceneLot } from "./sceneModel";
import { aabbVisible, estimateDrawCalls, type Aabb, type CityExtent } from "./perfBudget";

const dummy = new Matrix4();
const scratchPos = new Vector3();
const scratchQuat = new Quaternion();
const scratchScale = new Vector3();
const yAxis = new Vector3(0, 1, 0);
const xAxis = new Vector3(1, 0, 0);
const scratchBox: Aabb = { minX: 0, minZ: 0, maxX: 0, maxZ: 0 };
const scratchColor = new Color();

const LOT_COLORS: Record<SceneLot["kind"], string> = {
  plaza: "#d6d3d1",
  cleared: "#c4b59a",
  park: "#3f7d4e",
  trees: "#3f7d4e",
};

function refreshBounds(mesh: InstancedMesh): void {
  mesh.computeBoundingSphere();
}

export function fillBuildingMatrices(
  mesh: InstancedMesh,
  buildings: SceneBuilding[],
  view: Aabb | null,
): number {
  let visible = 0;
  for (let i = 0; i < buildings.length; i++) {
    const b = buildings[i];
    if (!b) continue;
    scratchBox.minX = b.x;
    scratchBox.minZ = b.z;
    scratchBox.maxX = b.x + b.w;
    scratchBox.maxZ = b.z + b.d;
    const show = view === null || aabbVisible(scratchBox, view);
    if (show) {
      dummy.makeScale(b.w, b.height, b.d);
      dummy.setPosition(b.x + b.w / 2, b.height / 2, b.z + b.d / 2);
      visible += 1;
    } else {
      dummy.makeScale(0, 0, 0);
      dummy.setPosition(b.x, -1000, b.z);
    }
    mesh.setMatrixAt(i, dummy);
  }
  mesh.instanceMatrix.needsUpdate = true;
  mesh.count = buildings.length;
  refreshBounds(mesh);
  return visible;
}

/** Fill an InstancedMesh from modular kit part instances (colors optional). */
export function fillKitPartMatrices(
  mesh: InstancedMesh,
  parts: BuildingPartInstance[],
  withColors = true,
): number {
  for (let i = 0; i < parts.length; i++) {
    const part = parts[i];
    if (!part) continue;
    scratchPos.set(part.x, part.y, part.z);
    scratchQuat.setFromAxisAngle(yAxis, part.rotY);
    scratchScale.set(part.sx, part.sy, part.sz);
    dummy.compose(scratchPos, scratchQuat, scratchScale);
    mesh.setMatrixAt(i, dummy);
    if (withColors) {
      mesh.setColorAt(i, scratchColor.set(part.color));
    }
  }
  mesh.count = parts.length;
  mesh.instanceMatrix.needsUpdate = true;
  if (withColors && mesh.instanceColor) mesh.instanceColor.needsUpdate = true;
  refreshBounds(mesh);
  return parts.length;
}

export function fillRoadMatrices(mesh: InstancedMesh, roads: RoadGraph): void {
  const nodes = new Map(roads.nodes.map((n) => [n.id, n.pos]));
  let i = 0;
  for (const edge of roads.edges) {
    const a = nodes.get(edge.from);
    const b = nodes.get(edge.to);
    if (!a || !b) continue;
    const dx = b.x - a.x;
    const dz = b.z - a.z;
    const len = Math.max(Math.hypot(dx, dz), 0.2);
    scratchPos.set((a.x + b.x) / 2, 0.04, (a.z + b.z) / 2);
    scratchQuat.setFromAxisAngle(yAxis, Math.atan2(dx, dz));
    scratchScale.set(edge.arterial ? 1.35 : 1.05, 0.08, len);
    dummy.compose(scratchPos, scratchQuat, scratchScale);
    mesh.setMatrixAt(i, dummy);
    i += 1;
  }
  mesh.count = i;
  mesh.instanceMatrix.needsUpdate = true;
  refreshBounds(mesh);
}

export function fillSidewalkMatrices(
  mesh: InstancedMesh,
  sidewalks: CitySceneModel["sidewalks"],
): void {
  for (let i = 0; i < sidewalks.length; i++) {
    const s = sidewalks[i];
    if (!s) continue;
    scratchPos.set(s.x + s.w / 2, 0.055, s.z + s.d / 2);
    scratchQuat.identity();
    scratchScale.set(s.w, 0.06, s.d);
    dummy.compose(scratchPos, scratchQuat, scratchScale);
    mesh.setMatrixAt(i, dummy);
  }
  mesh.count = sidewalks.length;
  mesh.instanceMatrix.needsUpdate = true;
  refreshBounds(mesh);
}

export function fillLotMatrices(mesh: InstancedMesh, lots: SceneLot[]): void {
  for (let i = 0; i < lots.length; i++) {
    const lot = lots[i];
    if (!lot) continue;
    scratchPos.set(lot.x + 1.5, 0.03, lot.z + 1.5);
    scratchQuat.setFromAxisAngle(xAxis, -Math.PI / 2);
    scratchScale.set(3.2, 3.2, 1);
    dummy.compose(scratchPos, scratchQuat, scratchScale);
    mesh.setMatrixAt(i, dummy);
    mesh.setColorAt(i, scratchColor.set(LOT_COLORS[lot.kind]));
  }
  mesh.count = lots.length;
  mesh.instanceMatrix.needsUpdate = true;
  if (mesh.instanceColor) mesh.instanceColor.needsUpdate = true;
  refreshBounds(mesh);
}

export function fillTreeMatrices(mesh: InstancedMesh, lots: SceneLot[]): number {
  let i = 0;
  for (const lot of lots) {
    if (lot.kind !== "trees" && lot.kind !== "park") continue;
    // Cluster 2–3 cones per park/plaza lot for a leafy miniature feel.
    const cluster = lot.kind === "park" ? 3 : 2;
    for (let t = 0; t < cluster; t++) {
      const ox = (t % 2) * 0.9 - 0.3;
      const oz = Math.floor(t / 2) * 0.9 - 0.2;
      const scale = 0.85 + (t % 3) * 0.12;
      dummy.makeScale(scale, scale, scale);
      dummy.setPosition(lot.x + 1.2 + ox, 1.0 * scale, lot.z + 1.2 + oz);
      mesh.setMatrixAt(i, dummy);
      i += 1;
    }
  }
  mesh.count = i;
  mesh.instanceMatrix.needsUpdate = true;
  refreshBounds(mesh);
  return i;
}

export function fillWaterMatrices(mesh: InstancedMesh, water: CitySceneModel["water"]): void {
  for (let i = 0; i < water.length; i++) {
    const plane = water[i];
    if (!plane) continue;
    scratchPos.set(plane.x + plane.w / 2, 0.02, plane.z + plane.d / 2);
    scratchQuat.setFromAxisAngle(xAxis, -Math.PI / 2);
    scratchScale.set(plane.w, plane.d, 1);
    dummy.compose(scratchPos, scratchQuat, scratchScale);
    mesh.setMatrixAt(i, dummy);
  }
  mesh.count = water.length;
  mesh.instanceMatrix.needsUpdate = true;
  refreshBounds(mesh);
}

export function fillMassingMatrices(mesh: InstancedMesh, model: CitySceneModel): void {
  let i = 0;
  for (const mass of model.massing) {
    const district = model.districts.find((d) => d.id === mass.districtId);
    if (!district) continue;
    dummy.makeScale(district.w * 0.7, mass.height, district.d * 0.7);
    dummy.setPosition(district.x + district.w / 2, mass.height / 2, district.z + district.d / 2);
    mesh.setMatrixAt(i, dummy);
    mesh.setColorAt(i, scratchColor.set(mass.color));
    i += 1;
  }
  mesh.count = i;
  mesh.instanceMatrix.needsUpdate = true;
  if (mesh.instanceColor) mesh.instanceColor.needsUpdate = true;
  refreshBounds(mesh);
}

export function cityViewFromCamera(x: number, z: number, radius: number): Aabb {
  return { minX: x - radius, minZ: z - radius, maxX: x + radius, maxZ: z + radius };
}

export function cityDrawCallEstimate(
  model: CitySceneModel,
  options: { contactShadows?: boolean } = {},
): number {
  const trees = model.lots.filter((lot) => lot.kind === "trees" || lot.kind === "park").length;
  const contactShadows = options.contactShadows !== false && model.buildings.length > 0;
  return estimateDrawCalls({
    buildings: model.buildings.length,
    roads: model.roads.edges.length,
    lots: model.lots.length,
    water: model.water.length,
    traffic: model.traffic.length,
    massing: model.massing.length,
    markers: 0,
    trees,
    contactShadows: contactShadows ? model.buildings.length : 0,
  });
}

export function shouldSkipBuildingMatrixFill(state: {
  keepAll: boolean;
  buildingsUnchanged: boolean;
  cameraUnchanged: boolean;
  alreadyFilled: boolean;
}): boolean {
  return state.keepAll && state.alreadyFilled && state.buildingsUnchanged && state.cameraUnchanged;
}

export function cityExtent(model: CitySceneModel): CityExtent {
  if (!model.districts.length) return { cx: 24, cz: 8, span: 80 };
  let minX = Infinity;
  let minZ = Infinity;
  let maxX = -Infinity;
  let maxZ = -Infinity;
  for (const d of model.districts) {
    minX = Math.min(minX, d.x);
    minZ = Math.min(minZ, d.z);
    maxX = Math.max(maxX, d.x + d.w);
    maxZ = Math.max(maxZ, d.z + d.d);
  }
  const width = maxX - minX;
  const depth = maxZ - minZ;
  const span = Math.max(width, depth, 16);
  const height = model.buildings.reduce((max, b) => Math.max(max, b.height), 0);
  return { cx: (minX + maxX) / 2, cz: (minZ + maxZ) / 2, span, width, depth, height };
}
