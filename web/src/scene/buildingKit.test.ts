import { describe, expect, it } from "vitest";
import {
  asArchetype,
  fnv1a64,
  massingFor,
  selectKit,
  type Archetype,
  type RoofStyle,
} from "./buildingKit";
import { emitBuildingParts, groupPartsByKind } from "./buildingParts";
import { paletteFor } from "./palettes";
import { facadeParamsFromKit } from "./facadeShader";

describe("buildingKit", () => {
  it("is deterministic for the same building id", () => {
    const a = selectKit("b_7f3a9c", "midrise", 220);
    const b = selectKit("b_7f3a9c", "midrise", 220);
    expect(a).toEqual(b);
    expect(fnv1a64("b_7f3a9c")).toBe(fnv1a64("b_7f3a9c"));
  });

  it("survives path renames by keying off stable id", () => {
    const before = selectKit("b_7f3a9c", "house", 40);
    const afterRename = selectKit("b_7f3a9c", "house", 40);
    expect(afterRename).toEqual(before);
  });

  it("changes kit when id changes", () => {
    expect(selectKit("b_aaaaaa", "tower", 640)).not.toEqual(selectKit("b_bbbbbb", "tower", 640));
  });

  it("maps tiers to silhouette archetypes including supertall", () => {
    expect(asArchetype("house")).toBe("house");
    expect(asArchetype("midrise")).toBe("midrise");
    expect(asArchetype("tower", 400)).toBe("tower");
    expect(asArchetype("tower", 1200)).toBe("tower");
    expect(asArchetype("tower", 1499)).toBe("tower");
    expect(asArchetype("tower", 1500)).toBe("supertall");
    expect(asArchetype("supertall")).toBe("supertall");
    expect(asArchetype("unknown")).toBe("house");
  });

  it("picks roof styles from the tier-allowed set", () => {
    const allowed: Record<Archetype, RoofStyle[]> = {
      house: ["gable", "flat"],
      midrise: ["flat", "mansard", "terraced"],
      tower: ["terraced", "crown", "flat"],
      supertall: ["crown", "terraced"],
    };
    for (const [tier, roofs] of Object.entries(allowed) as [Archetype, RoofStyle[]][]) {
      for (let i = 0; i < 24; i++) {
        const loc = tier === "house" ? 40 : 400;
        const kit = selectKit(`b_roof_${tier}_${String(i)}`, tier, loc);
        expect(roofs).toContain(kit.roof);
        expect(kit.archetype).toBe(tier);
      }
    }
  });

  it("maps tier to massing silhouette heights", () => {
    const house = massingFor("house", 40, "gable");
    const mid = massingFor("midrise", 220, "mansard");
    const tower = massingFor("tower", 640, "crown");
    const superTall = massingFor("supertall", 1600, "crown");
    expect(house.height).toBeLessThan(mid.height);
    expect(mid.height).toBeLessThan(tower.height);
    expect(tower.height).toBeLessThan(superTall.height);
    expect(house.stories).toBeLessThanOrEqual(2);
    expect(mid.stories).toBeGreaterThanOrEqual(2);
    expect(tower.setback).toBeGreaterThan(mid.setback);
    expect(superTall.setback).toBeGreaterThan(tower.setback);
  });

  it("enables cottage yard and midrise shopfront detailing", () => {
    const house = selectKit("b_cottage_a", "house", 50);
    expect(house.detailing.yard).toBe(true);
    expect(house.detailing.shopfront).toBe(false);
    const mid = selectKit("b_studio_a", "midrise", 200);
    expect(mid.detailing.shopfront).toBe(true);
    const tower = selectKit("b_sky_a", "tower", 700);
    expect(tower.detailing.curtainWall).toBe(true);
    expect(tower.detailing.penthouse).toBe(true);
  });
});

describe("buildingParts", () => {
  it("emits plinth, stories, and roof parts for a midrise", () => {
    const kit = selectKit("b_parts_mid", "midrise", 220);
    const parts = emitBuildingParts({
      id: "b_parts_mid",
      x: 2,
      z: 4,
      w: 3,
      d: 3,
      kit,
      palette: paletteFor("go"),
      facade: facadeParamsFromKit(220, "#d9ecec", "#38bdf8", kit.windowRhythm),
    });
    const kinds = new Set(parts.map((p) => p.kind));
    expect(kinds.has("plinth")).toBe(true);
    expect(kinds.has("shopfront")).toBe(true);
    expect(kinds.has("story")).toBe(true);
    expect([...kinds].some((k) => k.startsWith("roof_"))).toBe(true);
  });

  it("groups parts by kind for instancing", () => {
    const buildings = ["b_a", "b_b", "b_c"].map((id, i) => {
      const kit = selectKit(id, i === 2 ? "tower" : "house", i === 2 ? 600 : 40);
      return {
        id,
        x: i * 4,
        z: 0,
        w: 2,
        d: 2,
        kit,
        palette: paletteFor("ts"),
        facade: facadeParamsFromKit(40, "#eee", "#38b", kit.windowRhythm),
      };
    });
    const groups = groupPartsByKind(buildings);
    expect(groups.plinth.length).toBe(3);
    expect(groups.yard.length).toBeGreaterThan(0);
    expect(groups.story.length).toBeGreaterThan(0);
  });

  it("reports unclamped stacked kit height for short houses", () => {
    const kit = selectKit("b_short_house", "house", 20);
    const stacked =
      kit.massing.plinthHeight +
      kit.massing.groundHeight +
      kit.massing.stories * kit.massing.storyHeight +
      kit.massing.roofHeight;
    expect(stacked).toBeLessThan(2.4);
    const parts = emitBuildingParts({
      id: "b_short_house",
      x: 0,
      z: 0,
      w: 2,
      d: 2,
      kit,
      palette: paletteFor("go"),
      facade: facadeParamsFromKit(20, "#d9ecec", "#38bdf8", kit.windowRhythm),
    });
    const drawnTop = Math.max(...parts.map((p) => p.y + p.sy / 2));
    expect(kit.massing.height).toBeCloseTo(drawnTop, 5);
  });

  it("places HVAC and water towers on the main roof beside a penthouse", () => {
    const kit = selectKit("b_sky_a", "tower", 700);
    expect(kit.detailing.penthouse).toBe(true);
    expect(kit.detailing.hvac).toBe(true);
    const parts = emitBuildingParts({
      id: "b_sky_a",
      x: 0,
      z: 0,
      w: 4,
      d: 4,
      kit,
      palette: paletteFor("go"),
      facade: facadeParamsFromKit(700, "#d9ecec", "#38bdf8", kit.windowRhythm),
    });
    const roofParts = parts.filter((p) => p.kind.startsWith("roof_"));
    const roofTop = Math.max(...roofParts.map((p) => p.y + p.sy / 2));
    const penthouse = parts.find((p) => p.kind === "penthouse");
    const hvac = parts.find((p) => p.kind === "hvac");
    expect(penthouse).toBeDefined();
    expect(hvac).toBeDefined();
    if (!penthouse || !hvac) return;
    expect(hvac.y - hvac.sy / 2).toBeCloseTo(roofTop, 5);
    expect(penthouse.y - penthouse.sy / 2).toBeCloseTo(roofTop, 5);
    if (kit.detailing.waterTower) {
      const tower = parts.find((p) => p.kind === "water_tower");
      expect(tower).toBeDefined();
      if (tower) expect(tower.y - tower.sy / 2).toBeCloseTo(roofTop, 5);
    }
  });

  it("includes penthouse and rooftop equipment in building height", () => {
    const kit = selectKit("b_sky_a", "tower", 700);
    const parts = emitBuildingParts({
      id: "b_sky_a",
      x: 0,
      z: 0,
      w: 4,
      d: 4,
      kit,
      palette: paletteFor("go"),
      facade: facadeParamsFromKit(700, "#d9ecec", "#38bdf8", kit.windowRhythm),
    });
    const drawnTop = Math.max(...parts.map((p) => p.y + p.sy / 2));
    expect(kit.massing.height).toBeGreaterThanOrEqual(drawnTop - 1e-6);
    expect(kit.massing.height).toBeCloseTo(drawnTop, 5);
  });
});
