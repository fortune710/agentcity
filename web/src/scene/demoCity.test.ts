import { describe, expect, it } from "vitest";
import { createRichDemoCity, RICH_DEMO_CITY_SNAPSHOT } from "./demoCity";
import { buildCitySceneModel } from "./webgl2/sceneModel";

describe("demoCity", () => {
  it("builds 30–80 buildings across languages and tiers", () => {
    expect(RICH_DEMO_CITY_SNAPSHOT.buildings.length).toBeGreaterThanOrEqual(30);
    expect(RICH_DEMO_CITY_SNAPSHOT.buildings.length).toBeLessThanOrEqual(80);
    const langs = new Set(RICH_DEMO_CITY_SNAPSHOT.buildings.map((b) => b.language));
    const tiers = new Set(RICH_DEMO_CITY_SNAPSHOT.buildings.map((b) => b.tier));
    expect(langs.size).toBeGreaterThanOrEqual(4);
    expect(tiers.has("house")).toBe(true);
    expect(tiers.has("midrise")).toBe(true);
    expect(tiers.has("tower")).toBe(true);
  });

  it("densifies into a compact scene that fills the view", () => {
    const model = buildCitySceneModel(createRichDemoCity(40));
    expect(model.buildings.length).toBe(40);
    const span = Math.max(...model.districts.map((d) => d.w * d.d));
    expect(span).toBeLessThan(40 * 30);
    expect(model.sidewalks.length).toBeGreaterThan(0);
  });
});
