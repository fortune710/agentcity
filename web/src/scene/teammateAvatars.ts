import { Plane, Raycaster, Vector2, Vector3, type Camera } from "three";
import type { GroundPoint, Teammate } from "../state/presenceStore";
import type { CitySceneModel } from "./webgl2/sceneModel";

/** Where teammates are drawn in a city's scene. */
export interface AvatarPlacement {
  sessionId: string;
  username: string;
  avatarUrl: string;
  color: string;
  x: number;
  y: number;
  z: number;
  /** The building they are looking at, marked on its roof. */
  focus: { x: number; y: number; z: number; size: number } | null;
}

const COLORS = ["#e11d48", "#7c3aed", "#2563eb", "#0891b2", "#059669", "#ca8a04", "#ea580c"];
const ABOVE_GROUND = 1.8;
const ABOVE_ROOF = 1.6;
const STACK_STEP = 1.6;
const MAX_LABEL = 16;

/** One colour for a name, the same for everyone who sees it. */
export function teammateColor(username: string): string {
  let sum = 0;
  for (const char of username) sum = (sum * 31 + char.charCodeAt(0)) % 100_003;
  return COLORS[sum % COLORS.length] ?? "#2563eb";
}

export function teammateLabel(username: string): string {
  return username.length > MAX_LABEL ? `${username.slice(0, MAX_LABEL - 1)}…` : username;
}

/**
 * A teammate is drawn where they point, or else above the building they look
 * at. Positions come from the other user's scene, which is built from the same
 * city, so they agree.
 */
export function placeTeammates(
  model: CitySceneModel,
  teammates: readonly Teammate[],
): AvatarPlacement[] {
  const buildings = new Map(model.buildings.map((b) => [b.id, b]));
  const taken = new Map<string, number>();
  const placed: AvatarPlacement[] = [];
  for (const teammate of teammates) {
    const looked = buildings.get(teammate.focusedBuildingId ?? "");
    const focus = looked
      ? {
          x: looked.x + looked.w / 2,
          y: looked.height,
          z: looked.z + looked.d / 2,
          size: Math.max(looked.w, looked.d),
        }
      : null;
    const at = teammate.pos
      ? { x: teammate.pos.x, y: ABOVE_GROUND, z: teammate.pos.z }
      : focus && { x: focus.x, y: focus.y + ABOVE_ROOF, z: focus.z };
    if (!at) continue;
    const spot = `${String(Math.round(at.x))},${String(Math.round(at.z))}`;
    const below = taken.get(spot) ?? 0;
    taken.set(spot, below + 1);
    placed.push({
      sessionId: teammate.sessionId,
      username: teammate.username,
      avatarUrl: teammate.avatarUrl,
      color: teammateColor(teammate.username),
      x: at.x,
      y: at.y + below * STACK_STEP,
      z: at.z,
      focus,
    });
  }
  return placed;
}

const GROUND = new Plane(new Vector3(0, 1, 0), 0);

/** The place on the ground under the pointer. */
export function groundPoint(
  pointer: { clientX: number; clientY: number },
  rect: { left: number; top: number; width: number; height: number },
  camera: Camera,
): GroundPoint | null {
  if (rect.width === 0 || rect.height === 0) return null;
  const screen = new Vector2(
    ((pointer.clientX - rect.left) / rect.width) * 2 - 1,
    1 - ((pointer.clientY - rect.top) / rect.height) * 2,
  );
  const caster = new Raycaster();
  caster.setFromCamera(screen, camera);
  const hit = caster.ray.intersectPlane(GROUND, new Vector3());
  if (!hit) return null;
  const tenth = (value: number) => Math.round(value * 10) / 10;
  return { x: tenth(hit.x), z: tenth(hit.z) };
}
