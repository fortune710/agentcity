import { craneLayout } from "./construction";
import type { SceneBuilding } from "./sceneModel";

/** One axis-aligned box of a rig, by centre and size. */
export interface RigBox {
  x: number;
  y: number;
  z: number;
  sx: number;
  sy: number;
  sz: number;
  color: string;
}

const YELLOW = "#facc15";
const STEEL = "#cbd5e1";
const PLANK = "#b45309";
const HI_VIS = "#f97316";
/** One fewer than the liveries, and as many as a house has room to stand. */
const MAX_BANDS = 5;
const SCAFFOLD_GAP = 0.2;
const DECK_SPACING = 1.2;

function box(
  [x, y, z]: [number, number, number],
  [sx, sy, sz]: [number, number, number],
  color: string,
): RigBox {
  return { x, y, z, sx, sy, sz, color };
}

/** Workers along the front of a house, one hard hat colour per session. */
function groundCrew(building: SceneBuilding, level: number, bands: string[]): RigBox[] {
  const count = Math.max(3, bands.length);
  const z = building.z + building.d + 0.5;
  return Array.from({ length: count }, (_, i) => {
    const x = building.x + (building.w * (i + 0.5)) / count;
    const helmet = bands[i % Math.max(1, bands.length)] ?? YELLOW;
    return [
      box([x, 0.3 * level, z], [0.3, 0.6 * level, 0.3], HI_VIS),
      box([x, 0.71 * level, z], [0.4, 0.22 * level, 0.4], helmet),
    ];
  }).flat();
}

/** The four sides of a rectangle around the building at height `y`. */
function ring(building: SceneBuilding, y: number, thickness: number, color: string): RigBox[] {
  const width = building.w + SCAFFOLD_GAP * 2;
  const depth = building.d + SCAFFOLD_GAP * 2;
  const cx = building.x + building.w / 2;
  const cz = building.z + building.d / 2;
  return [-1, 1].flatMap((side) => [
    box([cx, y, cz + (side * depth) / 2], [width, thickness, 0.12], color),
    box([cx + (side * width) / 2, y, cz], [0.12, thickness, depth], color),
  ]);
}

function scaffold(building: SceneBuilding, level: number, bands: string[]): RigBox[] {
  const height = (building.height + 0.3) * level;
  const xs = [building.x - SCAFFOLD_GAP, building.x + building.w + SCAFFOLD_GAP];
  const zs = [building.z - SCAFFOLD_GAP, building.z + building.d + SCAFFOLD_GAP];
  const poles = xs.flatMap((x) =>
    zs.map((z) => box([x, height / 2, z], [0.12, height, 0.12], STEEL)),
  );
  const deckCount = Math.floor(height / DECK_SPACING);
  const decks = Array.from({ length: deckCount }, (_, i) =>
    ring(building, (i + 1) * DECK_SPACING, 0.08, PLANK),
  ).flat();
  const rims = bands.flatMap((color, i) =>
    ring(building, height - i * 0.32 * level, 0.22 * level, color),
  );
  return [...poles, ...decks, ...rims];
}

function climbingCrane(building: SceneBuilding, level: number, bands: string[]): RigBox[] {
  const { mast, jib, hook } = craneLayout(building, level);
  const climber = Math.min(building.height, mast.height);
  return [
    box([mast.x, mast.height / 2, mast.z], [0.28, mast.height, 0.28], YELLOW),
    box([jib.x, jib.y, mast.z], [jib.length, 0.22, 0.22], YELLOW),
    box([hook.x, (jib.y + hook.y) / 2, mast.z], [0.06, jib.y - hook.y, 0.06], STEEL),
    box([hook.x, hook.y, mast.z], [0.5, 0.35, 0.5], YELLOW),
    box([mast.x, climber, mast.z], [0.55, 0.8 * level, 0.55], STEEL),
    ...bands.map((color, i) =>
      box([mast.x, mast.height - (0.5 + i * 0.4) * level, mast.z], [0.6, 0.3 * level, 0.6], color),
    ),
  ];
}

/** Ground crew for a house, scaffolding for a mid-rise, climbing crane for a tower. */
export function rigBoxes(building: SceneBuilding, level: number, colors: string[]): RigBox[] {
  if (level <= 0) return [];
  const bands = colors.slice(0, MAX_BANDS);
  if (building.tier === "house") return groundCrew(building, level, bands);
  if (building.tier === "midrise") return scaffold(building, level, bands);
  return climbingCrane(building, level, bands);
}

export function lampPosition(building: SceneBuilding) {
  return {
    x: building.x + building.w / 2,
    y: building.height + 0.5,
    z: building.z + building.d / 2,
  };
}
