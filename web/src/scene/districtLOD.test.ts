import { describe, expect, it } from "vitest";
import { DISTRICT_LOD_DISTANCE, mergeDistrictMassing, shouldUseDistrictLOD } from "./districtLOD";

describe("districtLOD", () => {
  it("switches to merged blocks past the distance threshold", () => {
    expect(shouldUseDistrictLOD(DISTRICT_LOD_DISTANCE - 1)).toBe(false);
    expect(shouldUseDistrictLOD(DISTRICT_LOD_DISTANCE)).toBe(true);
  });

  it("aggregates massing per district", () => {
    const massing = mergeDistrictMassing(
      [
        { districtId: "dst_a", loc: 100, language: "go" },
        { districtId: "dst_a", loc: 50, language: "go" },
        { districtId: "dst_b", loc: 10, language: "ts" },
      ],
      (lang) => ({ accent: lang === "go" ? "#38bdf8" : "#3b82f6" }),
    );
    expect(massing).toHaveLength(2);
    expect(massing.find((m) => m.districtId === "dst_a")?.color).toBe("#38bdf8");
  });
});
