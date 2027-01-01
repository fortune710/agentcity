import type { Growth } from "../../state/buildingAnimationController";
import { selectKit } from "../buildingKit";
import type { SceneBuilding } from "./sceneModel";

const CRANE_CLEARANCE = 3;
const CRANE_GAP = 0.5;

/** Height scale, relative to its final height, for every building that is growing. */
export function growthScales(
  buildings: SceneBuilding[],
  growth: Record<string, Growth>,
): Record<string, number> {
  const scales: Record<string, number> = {};
  for (const { id, height } of buildings) {
    const change = growth[id];
    if (!change || height <= 0) continue;
    const from = selectKit(id, change.from.tier, change.from.loc).massing.height;
    const start = from / height;
    scales[id] = start + (1 - start) * change.progress;
  }
  return scales;
}

interface GroundedPart {
  buildingId: string;
  y: number;
  sy: number;
  floors: number;
}

export function scaleParts<T extends GroundedPart>(
  parts: T[],
  scales: Record<string, number>,
): T[] {
  // The same array back keeps idle re-renders from refilling every instance.
  if (Object.keys(scales).length === 0) return parts;
  return parts.map((part) => {
    const scale = scales[part.buildingId];
    if (scale === undefined) return part;
    return {
      ...part,
      y: part.y * scale,
      sy: part.sy * scale,
      floors: Math.max(1, Math.round(part.floors * scale)),
    };
  });
}

export function craneLayout(building: SceneBuilding, level: number) {
  const height = (building.height + CRANE_CLEARANCE) * level;
  const x = building.x + building.w / 2 + CRANE_GAP;
  const reach = building.w + CRANE_GAP * 2;
  return {
    mast: { x, z: building.z, height },
    // The jib reaches back over the building; the hook hangs near its far end.
    jib: { x: x - reach / 2 + CRANE_GAP, y: height, length: reach },
    hook: { x: x - reach + CRANE_GAP * 2, y: height - CRANE_CLEARANCE * 0.3 * level },
  };
}
