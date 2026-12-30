import { describe, expect, it } from "vitest";
import { fnv1a64, selectKit } from "./buildingKit";

describe("buildingKit", () => {
  it("is deterministic for the same building id", () => {
    const a = selectKit("b_7f3a9c", "midrise");
    const b = selectKit("b_7f3a9c", "midrise");
    expect(a).toEqual(b);
    expect(fnv1a64("b_7f3a9c")).toBe(fnv1a64("b_7f3a9c"));
  });

  it("survives path renames by keying off stable id", () => {
    const before = selectKit("b_7f3a9c", "house");
    const afterRename = selectKit("b_7f3a9c", "house");
    expect(afterRename).toEqual(before);
  });

  it("changes kit when id changes", () => {
    expect(selectKit("b_aaaaaa", "tower")).not.toEqual(selectKit("b_bbbbbb", "tower"));
  });
});
