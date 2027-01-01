import { findPath, type RoadGraph, type Vec2 } from "../roadGraph";
import type { CitySceneModel } from "./sceneModel";

const SLOT_OFFSETS = [0, 3, -3];
const CURB_INSET = 0.45;
const PULL_OVER_DISTANCE = 1.5;

export interface Stop {
  buildingId: string;
  slot: number;
}

export interface Leg {
  from: string | null;
  fromSlot: number;
  to: string | null;
  slot: number;
  progress: number;
}

interface Curb {
  /** Point on the road centreline. */
  at: Vec2;
  /** Ends of the road segment `at` lies on. */
  ends: [string, string];
  /** Unit vector from the road toward the building. */
  inward: Vec2;
}

const NO_SHIFT: Vec2 = { x: 0, z: 0 };

function distance(a: Vec2, b: Vec2): number {
  return Math.hypot(a.x - b.x, a.z - b.z);
}

function pathLength(points: Vec2[]): number {
  return points.reduce((sum, point, i) => sum + distance(points[i - 1] ?? point, point), 0);
}

function clamp(value: number, min: number, max: number): number {
  return Math.min(max, Math.max(min, value));
}

/** The closest stretch of the building's district ring road, offset along it by slot. */
function curbFor(model: CitySceneModel, nodes: Map<string, Vec2>, stop: Stop): Curb | null {
  const building = model.buildings.find((candidate) => candidate.id === stop.buildingId);
  if (!building) return null;
  const centre = { x: building.x + building.w / 2, z: building.z + building.d / 2 };
  let best: { curb: Curb; gap: number } | null = null;
  for (let i = 0; i < 4; i++) {
    const ends: [string, string] = [
      `${building.districtId}_c${String(i)}`,
      `${building.districtId}_c${String((i + 1) % 4)}`,
    ];
    const a = nodes.get(ends[0]);
    const b = nodes.get(ends[1]);
    if (!a || !b) continue;
    const length = distance(a, b) || 1;
    const along = { x: (b.x - a.x) / length, z: (b.z - a.z) / length };
    const t = clamp((centre.x - a.x) * along.x + (centre.z - a.z) * along.z, 0, length);
    const gap = distance(centre, { x: a.x + along.x * t, z: a.z + along.z * t });
    if (best && gap >= best.gap) continue;
    const parked = clamp(t + (SLOT_OFFSETS[stop.slot] ?? 0), 0, length);
    const at = { x: a.x + along.x * parked, z: a.z + along.z * parked };
    // Corners run clockwise in x/z, so the district interior is to the left of each edge.
    best = { gap, curb: { at, ends, inward: { x: -along.z, z: along.x } } };
  }
  return best?.curb ?? null;
}

/** Where idle trucks come from: the road corner nearest the default camera. */
function depot(roads: RoadGraph): Curb | null {
  const [node] = [...roads.nodes].sort(
    (a, b) => b.pos.x + b.pos.z - (a.pos.x + a.pos.z) || a.id.localeCompare(b.id),
  );
  return node ? { at: node.pos, ends: [node.id, node.id], inward: NO_SHIFT } : null;
}

function drive(roads: RoadGraph, nodes: Map<string, Vec2>, from: Curb, to: Curb): Vec2[] {
  if (from.ends[0] === to.ends[0] && from.ends[1] === to.ends[1]) return [from.at, to.at];
  let best: { points: Vec2[]; length: number } | null = null;
  for (const start of new Set(from.ends)) {
    for (const end of new Set(to.ends)) {
      const path = findPath(roads, start, end);
      if (!path) continue;
      const points = [from.at, ...path.flatMap((id) => nodes.get(id) ?? []), to.at];
      const length = pathLength(points);
      if (!best || length < best.length) best = { points, length };
    }
  }
  return best?.points ?? [from.at, to.at];
}

function plan(model: CitySceneModel, from: Stop | null, to: Stop | null) {
  const nodes = new Map(model.roads.nodes.map((node) => [node.id, node.pos]));
  const start = from ? curbFor(model, nodes, from) : depot(model.roads);
  const end = to ? curbFor(model, nodes, to) : depot(model.roads);
  if (!start || !end) return null;
  return { points: drive(model.roads, nodes, start, end), start, end };
}

/** Road centreline from one stop to another; a null stop is the depot. */
export function truckRoute(
  model: CitySceneModel,
  from: Stop | null,
  to: Stop | null,
): Vec2[] | null {
  return plan(model, from, to)?.points ?? null;
}

export function pointAlong(route: Vec2[], progress: number): Vec2 & { heading: number } {
  let remaining = pathLength(route) * clamp(progress, 0, 1);
  let pose = { ...(route[0] ?? NO_SHIFT), heading: 0 };
  for (let i = 1; i < route.length; i++) {
    const a = route[i - 1] ?? NO_SHIFT;
    const b = route[i] ?? NO_SHIFT;
    const length = distance(a, b);
    if (length < 1e-6) continue;
    const t = Math.min(1, remaining / length);
    const heading = Math.atan2(a.z - b.z, b.x - a.x);
    pose = { x: a.x + (b.x - a.x) * t, z: a.z + (b.z - a.z) * t, heading };
    if (remaining <= length) break;
    remaining -= length;
  }
  return pose;
}

/** Builds a pose function for one leg so the route is planned once per leg. */
export function legPoser(model: CitySceneModel, leg: Omit<Leg, "progress">) {
  const route = plan(
    model,
    leg.from === null ? null : { buildingId: leg.from, slot: leg.fromSlot },
    leg.to === null ? null : { buildingId: leg.to, slot: leg.slot },
  );
  if (!route) return null;
  const length = pathLength(route.points);
  return (progress: number) => {
    const pose = pointAlong(route.points, progress);
    const travelled = length * progress;
    const leaving = Math.max(0, 1 - travelled / PULL_OVER_DISTANCE) * CURB_INSET;
    const arriving = Math.max(0, 1 - (length - travelled) / PULL_OVER_DISTANCE) * CURB_INSET;
    return {
      x: pose.x + route.start.inward.x * leaving + route.end.inward.x * arriving,
      z: pose.z + route.start.inward.z * leaving + route.end.inward.z * arriving,
      heading: pose.heading,
    };
  };
}

export function truckPose(model: CitySceneModel, leg: Leg) {
  return legPoser(model, leg)?.(leg.progress) ?? null;
}
