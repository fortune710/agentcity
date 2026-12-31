/** Emits instanced modular kit parts for a scene building. */

import {
  HVAC_HEIGHT,
  PENTHOUSE_HEIGHT,
  WATER_TOWER_HEIGHT,
  type KitSelection,
  type RoofStyle,
} from "./buildingKit";
import type { Palette } from "./palettes";

export type PartKind =
  | "plinth"
  | "shopfront"
  | "story"
  | "balcony"
  | "yard"
  | "roof_gable"
  | "roof_flat"
  | "roof_terraced"
  | "roof_crown"
  | "roof_mansard"
  | "penthouse"
  | "hvac"
  | "water_tower";

export interface BuildingPartInstance {
  kind: PartKind;
  buildingId: string;
  /** World-space center. */
  x: number;
  y: number;
  z: number;
  /** Scale of a unit 1×1×1 box (or cone for water tower). */
  sx: number;
  sy: number;
  sz: number;
  /** Y-axis rotation in radians (gable ridge alignment). */
  rotY: number;
  color: string;
  accent: string;
  /** Facade shader floors hint (stories only). */
  floors: number;
  rhythm: number;
}

export interface PartSourceBuilding {
  id: string;
  x: number;
  z: number;
  w: number;
  d: number;
  kit: KitSelection;
  palette: Palette;
  facade: { floors: number; windowRhythm: number };
}

function roofKind(roof: RoofStyle): PartKind {
  switch (roof) {
    case "gable":
      return "roof_gable";
    case "flat":
      return "roof_flat";
    case "terraced":
      return "roof_terraced";
    case "crown":
      return "roof_crown";
    case "mansard":
      return "roof_mansard";
  }
}

/** Expand one building into modular miniature parts (deterministic). */
export function emitBuildingParts(b: PartSourceBuilding): BuildingPartInstance[] {
  const { kit, palette } = b;
  const { massing, detailing, roof } = kit;
  const cx = b.x + b.w / 2;
  const cz = b.z + b.d / 2;
  const parts: BuildingPartInstance[] = [];
  let y = 0;

  const push = (
    kind: PartKind,
    sy: number,
    opts: {
      sx?: number;
      sz?: number;
      yCenter?: number;
      color?: string;
      rotY?: number;
      floors?: number;
      rhythm?: number;
      dx?: number;
      dz?: number;
    } = {},
  ) => {
    const sx = opts.sx ?? b.w;
    const sz = opts.sz ?? b.d;
    const yCenter = opts.yCenter ?? y + sy / 2;
    parts.push({
      kind,
      buildingId: b.id,
      x: cx + (opts.dx ?? 0),
      y: yCenter,
      z: cz + (opts.dz ?? 0),
      sx,
      sy,
      sz,
      rotY: opts.rotY ?? 0,
      color: opts.color ?? palette.facade,
      accent: palette.accent,
      floors: opts.floors ?? 1,
      rhythm: opts.rhythm ?? b.facade.windowRhythm,
    });
  };

  // Plinth / base
  push("plinth", massing.plinthHeight, {
    sx: b.w * 1.06,
    sz: b.d * 1.06,
    color: "#9ca3af",
  });
  y += massing.plinthHeight;

  if (detailing.yard) {
    push("yard", 0.06, {
      sx: b.w * 1.55,
      sz: b.d * 1.55,
      yCenter: 0.04,
      color: "#4d7c57",
    });
  }

  // Ground floor / shopfront
  const groundColor = detailing.shopfront ? palette.accent : palette.facade;
  push(detailing.shopfront ? "shopfront" : "story", massing.groundHeight, {
    color: groundColor,
    floors: 1,
  });
  y += massing.groundHeight;

  // Repeatable window-band stories with optional tower setbacks
  for (let i = 0; i < massing.stories; i++) {
    const t = massing.stories <= 1 ? 0 : i / (massing.stories - 1);
    const inset = massing.setback * t;
    const sx = b.w * (1 - inset);
    const sz = b.d * (1 - inset);
    push("story", massing.storyHeight, {
      sx,
      sz,
      color: detailing.curtainWall && i % 3 === 2 ? palette.accent : palette.facade,
      floors: massing.stories,
      rhythm: b.facade.windowRhythm,
    });
    if (detailing.balcony && i > 0 && i % 2 === 0) {
      push("balcony", massing.storyHeight * 0.35, {
        sx: sx * 1.08,
        sz: 0.28,
        yCenter: y + massing.storyHeight * 0.35,
        dz: sz / 2 + 0.12,
        color: palette.accent,
      });
    }
    y += massing.storyHeight;
  }

  // Roof archetype
  const rk = roofKind(roof);
  if (roof === "gable") {
    push(rk, massing.roofHeight, {
      sx: b.w * 1.02,
      sz: b.d * 1.02,
      color: palette.roof,
      rotY: kit.variant % 2 === 0 ? 0 : Math.PI / 2,
    });
  } else if (roof === "terraced") {
    push(rk, massing.roofHeight * 0.55, {
      sx: b.w * 0.92,
      sz: b.d * 0.92,
      color: palette.roof,
    });
    push(rk, massing.roofHeight * 0.45, {
      sx: b.w * 0.72,
      sz: b.d * 0.72,
      yCenter: y + massing.roofHeight * 0.55 + massing.roofHeight * 0.225,
      color: palette.roof,
    });
  } else if (roof === "crown") {
    push(rk, massing.roofHeight * 0.55, {
      sx: b.w * 0.7,
      sz: b.d * 0.7,
      color: palette.roof,
    });
    push(rk, massing.roofHeight * 0.45, {
      sx: b.w * 0.35,
      sz: b.d * 0.35,
      yCenter: y + massing.roofHeight * 0.55 + massing.roofHeight * 0.225,
      color: palette.accent,
    });
  } else if (roof === "mansard") {
    push(rk, massing.roofHeight, {
      sx: b.w * 1.04,
      sz: b.d * 1.04,
      color: palette.roof,
    });
  } else {
    push(rk, massing.roofHeight, {
      sx: b.w * 1.02,
      sz: b.d * 1.02,
      color: palette.roof,
    });
  }
  y += massing.roofHeight;
  const roofY = y;

  if (detailing.penthouse) {
    push("penthouse", PENTHOUSE_HEIGHT, {
      sx: b.w * 0.45,
      sz: b.d * 0.45,
      color: "#d6d3d1",
    });
  }

  if (detailing.hvac) {
    y = roofY;
    push("hvac", HVAC_HEIGHT, {
      sx: Math.min(0.7, b.w * 0.35),
      sz: Math.min(0.55, b.d * 0.3),
      dx: b.w * 0.15,
      dz: -b.d * 0.1,
      color: "#64748b",
    });
  }

  if (detailing.waterTower) {
    y = roofY;
    push("water_tower", WATER_TOWER_HEIGHT, {
      sx: 0.55,
      sz: 0.55,
      dx: -b.w * 0.2,
      dz: b.d * 0.15,
      color: "#94a3b8",
    });
  }

  return parts;
}

export function groupPartsByKind(
  buildings: PartSourceBuilding[],
): Record<PartKind, BuildingPartInstance[]> {
  const empty = (): BuildingPartInstance[] => [];
  const groups: Record<PartKind, BuildingPartInstance[]> = {
    plinth: empty(),
    shopfront: empty(),
    story: empty(),
    balcony: empty(),
    yard: empty(),
    roof_gable: empty(),
    roof_flat: empty(),
    roof_terraced: empty(),
    roof_crown: empty(),
    roof_mansard: empty(),
    penthouse: empty(),
    hvac: empty(),
    water_tower: empty(),
  };
  for (const b of buildings) {
    for (const part of emitBuildingParts(b)) {
      groups[part.kind].push(part);
    }
  }
  return groups;
}

export const ALL_PART_KINDS: PartKind[] = [
  "plinth",
  "shopfront",
  "story",
  "balcony",
  "yard",
  "roof_gable",
  "roof_flat",
  "roof_terraced",
  "roof_crown",
  "roof_mansard",
  "penthouse",
  "hvac",
  "water_tower",
];
