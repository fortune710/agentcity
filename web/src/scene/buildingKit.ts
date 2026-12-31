/** Deterministic modular building kit selection from rename-stable IDs. */

export type RoofStyle = "gable" | "flat" | "terraced" | "crown" | "mansard";
export type Archetype = "house" | "midrise" | "tower" | "supertall";
export type WindowRhythm = "tight" | "wide" | "ribbon" | "sparse";

export interface KitDetailing {
  shopfront: boolean;
  balcony: boolean;
  penthouse: boolean;
  hvac: boolean;
  waterTower: boolean;
  yard: boolean;
  curtainWall: boolean;
}

export interface MassingProfile {
  /** Number of repeatable window-band stories above the ground floor. */
  stories: number;
  /** Base / plinth height in world units. */
  plinthHeight: number;
  /** Ground-floor (shopfront or residential) height. */
  groundHeight: number;
  /** Height of each window-band story. */
  storyHeight: number;
  /** Roof / crown vertical contribution. */
  roofHeight: number;
  /** Horizontal setback fraction for tower shoulders (0–0.35). */
  setback: number;
  /** Total building height, including penthouse and rooftop equipment. */
  height: number;
}

export interface KitSelection {
  archetype: Archetype;
  roof: RoofStyle;
  windowRhythm: WindowRhythm;
  variant: number;
  detailing: KitDetailing;
  massing: MassingProfile;
}

export const PENTHOUSE_HEIGHT = 0.9;
export const HVAC_HEIGHT = 0.35;
export const WATER_TOWER_HEIGHT = 1.1;

const HOUSE_ROOFS: RoofStyle[] = ["gable", "flat"];
const MIDRISE_ROOFS: RoofStyle[] = ["flat", "mansard", "terraced"];
const TOWER_ROOFS: RoofStyle[] = ["terraced", "crown", "flat"];
const SUPERTALL_ROOFS: RoofStyle[] = ["crown", "terraced"];
const WINDOWS: WindowRhythm[] = ["tight", "wide", "ribbon", "sparse"];

/** FNV-1a 64-bit over UTF-8 bytes of building.id */
export function fnv1a64(id: string): bigint {
  let hash = 0xcbf29ce484222325n;
  const prime = 0x100000001b3n;
  for (let i = 0; i < id.length; i++) {
    hash ^= BigInt(id.charCodeAt(i));
    hash = (hash * prime) & 0xffffffffffffffffn;
  }
  return hash;
}

export function asArchetype(tier: string, loc = 0): Archetype {
  if (tier === "supertall" || (tier === "tower" && loc >= 1500)) return "supertall";
  if (tier === "tower" || tier === "midrise" || tier === "house") return tier;
  return "house";
}

function roofsFor(archetype: Archetype): RoofStyle[] {
  switch (archetype) {
    case "house":
      return HOUSE_ROOFS;
    case "midrise":
      return MIDRISE_ROOFS;
    case "tower":
      return TOWER_ROOFS;
    case "supertall":
      return SUPERTALL_ROOFS;
  }
}

/** Tier → massing silhouette used by both renderers. */
export function massingFor(archetype: Archetype, loc: number, roof: RoofStyle): MassingProfile {
  const floors = Math.max(1, Math.round(loc / 25));
  switch (archetype) {
    case "house": {
      const stories = Math.min(2, Math.max(0, floors - 1));
      const plinthHeight = 0.18;
      const groundHeight = 1.1;
      const storyHeight = 0.95;
      const roofHeight = roof === "gable" ? 0.85 : 0.35;
      const height = plinthHeight + groundHeight + stories * storyHeight + roofHeight;
      return {
        stories,
        plinthHeight,
        groundHeight,
        storyHeight,
        roofHeight,
        setback: 0,
        height,
      };
    }
    case "midrise": {
      const stories = Math.min(8, Math.max(2, floors));
      const plinthHeight = 0.22;
      const groundHeight = 1.35;
      const storyHeight = 0.95;
      let roofHeight = 0.4;
      if (roof === "mansard") roofHeight = 1.1;
      else if (roof === "terraced") roofHeight = 0.9;
      const height = plinthHeight + groundHeight + stories * storyHeight + roofHeight;
      return {
        stories,
        plinthHeight,
        groundHeight,
        storyHeight,
        roofHeight,
        setback: 0.04,
        height,
      };
    }
    case "tower": {
      const stories = Math.min(24, Math.max(10, floors));
      const plinthHeight = 0.28;
      const groundHeight = 1.5;
      const storyHeight = 1.05;
      let roofHeight = 0.55;
      if (roof === "crown") roofHeight = 2.2;
      else if (roof === "terraced") roofHeight = 1.6;
      const height = plinthHeight + groundHeight + stories * storyHeight + roofHeight;
      return {
        stories,
        plinthHeight,
        groundHeight,
        storyHeight,
        roofHeight,
        setback: 0.12,
        height,
      };
    }
    case "supertall": {
      const stories = Math.min(48, Math.max(28, floors));
      const plinthHeight = 0.35;
      const groundHeight = 1.8;
      const storyHeight = 1.1;
      const roofHeight = roof === "crown" ? 3.4 : 2.2;
      const height = plinthHeight + groundHeight + stories * storyHeight + roofHeight;
      return {
        stories,
        plinthHeight,
        groundHeight,
        storyHeight,
        roofHeight,
        setback: 0.18,
        height,
      };
    }
  }
}

function detailingFor(archetype: Archetype, h: bigint): KitDetailing {
  const bit = (shift: number) => Number((h >> BigInt(shift)) & 1n) === 1;
  switch (archetype) {
    case "house":
      return {
        shopfront: false,
        balcony: false,
        penthouse: false,
        hvac: bit(24),
        waterTower: false,
        yard: true,
        curtainWall: false,
      };
    case "midrise":
      return {
        shopfront: true,
        balcony: bit(25),
        penthouse: bit(26),
        hvac: true,
        waterTower: bit(27),
        yard: false,
        curtainWall: false,
      };
    case "tower":
      return {
        shopfront: true,
        balcony: bit(25),
        penthouse: true,
        hvac: true,
        waterTower: bit(27),
        yard: false,
        curtainWall: true,
      };
    case "supertall":
      return {
        shopfront: true,
        balcony: false,
        penthouse: true,
        hvac: true,
        waterTower: true,
        yard: false,
        curtainWall: true,
      };
  }
}

export function selectKit(buildingId: string, tier: string, loc = 80): KitSelection {
  const archetype = asArchetype(tier, loc);
  const h = fnv1a64(buildingId);
  const roofs = roofsFor(archetype);
  const roof = roofs[Number(h % BigInt(roofs.length))] ?? "flat";
  const windowRhythm = WINDOWS[Number((h >> 8n) % BigInt(WINDOWS.length))] ?? "tight";
  const variant = Number((h >> 16n) % 8n);
  const detailing = detailingFor(archetype, h);
  const massing = massingFor(archetype, loc, roof);
  massing.height = kitTotalHeight(massing, detailing);
  return {
    archetype,
    roof,
    windowRhythm,
    variant,
    detailing,
    massing,
  };
}

/** Roof-top of the stacked kit, then the tallest rooftop part sitting on that roof. */
export function kitTotalHeight(massing: MassingProfile, detailing: KitDetailing): number {
  const roofTop =
    massing.plinthHeight +
    massing.groundHeight +
    massing.stories * massing.storyHeight +
    massing.roofHeight;
  let top = roofTop;
  if (detailing.penthouse) top = Math.max(top, roofTop + PENTHOUSE_HEIGHT);
  if (detailing.hvac) top = Math.max(top, roofTop + HVAC_HEIGHT);
  if (detailing.waterTower) top = Math.max(top, roofTop + WATER_TOWER_HEIGHT);
  return top;
}
