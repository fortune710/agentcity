import { describe, expect, it } from "vitest";
import { allLanguageIds, paletteFor } from "./palettes";

describe("palettes", () => {
  it("maps every canonical language ID to a Miniature Metropolis tint", () => {
    for (const id of allLanguageIds()) {
      const p = paletteFor(id);
      expect(p.facade).toMatch(/^#/);
      expect(p.accent).toMatch(/^#/);
      expect(p.roof).toMatch(/^#/);
    }
  });

  it("falls back to other for unknown languages", () => {
    expect(paletteFor("cobol")).toEqual(paletteFor("other"));
  });
});
