import { describe, expect, it } from "vitest";
import { resolveTestVisual } from "./testEffects";

describe("testEffects", () => {
  it("maps fail to fire and stale pass to faded flag", () => {
    expect(resolveTestVisual("fail", "pass", false)).toBe("fire");
    expect(resolveTestVisual("pass", "fail", false)).toBe("extinguish");
    expect(resolveTestVisual("pass", "pass", true)).toBe("fadedFlag");
  });
});
