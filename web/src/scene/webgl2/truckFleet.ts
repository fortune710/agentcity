import { BoxGeometry, BufferAttribute, Color, type BufferGeometry } from "three";
import { mergeGeometries } from "three/examples/jsm/utils/BufferGeometryUtils.js";
import { CURB_SLOTS, DRIVE_MS, type Truck } from "../../state/crewController";
import { fnv1a64 } from "../buildingKit";
import type { CitySceneModel } from "./sceneModel";
import { legPoser, truckPose } from "./truckRoute";

/** Bold liveries that stay clear of the amber traffic and yellow cranes. */
const LIVERIES = ["#ec4899", "#22d3ee", "#a855f7", "#4ade80", "#f43f5e", "#f8fafc"];
/** Longest the drawn truck may run ahead of the 50 ms controller tick. */
const LEAD_MS = 60;

export function truckColor(session: string): string {
  return LIVERIES[Number(fnv1a64(session) % BigInt(LIVERIES.length))] ?? "#ec4899";
}

export interface TruckDraw {
  x: number;
  z: number;
  heading: number;
  color: string;
}

function isQueued(truck: Truck): boolean {
  return truck.progress >= 1 && truck.to !== null && truck.slot >= CURB_SLOTS;
}

/** Turns controller trucks into per-frame poses, planning each leg's route once. */
export function createFleet(model: CitySceneModel) {
  const legs = new Map<string, { key: string; shown: number; pose: ReturnType<typeof legPoser> }>();
  return {
    frame(trucks: Truck[], dtMs: number): TruckDraw[] {
      const sessions = new Set(trucks.map((truck) => truck.session));
      for (const session of legs.keys()) if (!sessions.has(session)) legs.delete(session);
      const draws: TruckDraw[] = [];
      for (const truck of trucks) {
        const key = [truck.from, truck.fromSlot, truck.to, truck.slot].join("|");
        let leg = legs.get(truck.session);
        if (leg?.key !== key) {
          leg = { key, shown: truck.progress, pose: legPoser(model, truck) };
          legs.set(truck.session, leg);
        } else {
          const limit = Math.min(1, truck.progress + LEAD_MS / DRIVE_MS);
          leg.shown = Math.max(truck.progress, Math.min(limit, leg.shown + dtMs / DRIVE_MS));
        }
        if (!leg.pose || isQueued(truck)) continue;
        draws.push({ ...leg.pose(leg.shown), color: truckColor(truck.session) });
      }
      return draws;
    },
  };
}

export function overflowBadges(model: CitySceneModel, trucks: Truck[]) {
  const counts = new Map<string, number>();
  for (const truck of trucks) {
    if (truck.to !== null && isQueued(truck)) counts.set(truck.to, (counts.get(truck.to) ?? 0) + 1);
  }
  return [...counts].flatMap(([buildingId, count]) => {
    const leg = { from: null, fromSlot: 0, to: buildingId, slot: 0, progress: 1 };
    const pose = truckPose(model, leg);
    return pose ? [{ buildingId, count, x: pose.x, z: pose.z }] : [];
  });
}

const DARK = "#1f2937";
const GLASS = "#93c5fd";
/** Instance colour multiplies vertex colour, so white parts take the session livery. */
const LIVERY = "#ffffff";

type Triple = [number, number, number];

/** Baked in because the truck is unlit: tops brightest, then ends, then flanks. */
function faceShade(x: number, y: number): number {
  if (y > 0.5) return 1;
  return Math.abs(x) > 0.5 ? 0.82 : 0.66;
}

export function shadedBox(size: Triple, at: Triple, color: string, tilt = 0): BufferGeometry {
  const geometry = new BoxGeometry(...size);
  geometry.rotateZ(tilt);
  geometry.translate(...at);
  const { r, g, b } = new Color(color);
  const normal = geometry.getAttribute("normal");
  const colors = new Float32Array(normal.count * 3);
  for (let i = 0; i < normal.count; i++) {
    const shade = faceShade(normal.getX(i), normal.getY(i));
    colors.set([r * shade, g * shade, b * shade], i * 3);
  }
  geometry.setAttribute("color", new BufferAttribute(colors, 3));
  return geometry;
}

/** Utility truck facing +x with its wheels on the ground. */
export function truckGeometry(): BufferGeometry {
  const wheels = [-0.7, 0.65].flatMap((x) =>
    [-0.48, 0.48].map((z) => shadedBox([0.42, 0.42, 0.18], [x, 0.21, z], DARK)),
  );
  return mergeGeometries([
    ...wheels,
    shadedBox([2.1, 0.2, 0.9], [0, 0.42, 0], DARK),
    shadedBox([0.7, 0.75, 0.95], [0.68, 0.9, 0], LIVERY),
    shadedBox([0.08, 0.3, 0.8], [1.05, 1.02, 0], GLASS),
    shadedBox([1.25, 0.5, 0.95], [-0.42, 0.77, 0], LIVERY),
    shadedBox([0.22, 0.4, 0.22], [-0.8, 1.2, 0], DARK),
    shadedBox([1.5, 0.14, 0.14], [-0.2, 1.52, 0], LIVERY, 0.22),
  ]);
}
