/** Deterministic modular building kit selection from rename-stable IDs. */

export type RoofStyle = "gable" | "flat" | "terraced" | "crown" | "mansard";
export type Archetype = "house" | "midrise" | "tower";
export type WindowRhythm = "tight" | "wide" | "ribbon" | "sparse";

export interface KitSelection {
  archetype: Archetype;
  roof: RoofStyle;
  windowRhythm: WindowRhythm;
  variant: number;
}

const ROOFS: RoofStyle[] = ["gable", "flat", "terraced", "crown", "mansard"];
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

export function selectKit(buildingId: string, tier: Archetype): KitSelection {
  const h = fnv1a64(buildingId);
  const roof = ROOFS[Number(h % BigInt(ROOFS.length))] ?? "flat";
  const windowRhythm = WINDOWS[Number((h >> 8n) % BigInt(WINDOWS.length))] ?? "tight";
  const variant = Number((h >> 16n) % 8n);
  return { archetype: tier, roof, windowRhythm, variant };
}
