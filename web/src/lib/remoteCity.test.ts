import { describe, expect, it } from "vitest";
import { CITY_ID } from "../test/cityApi";
import { cityIdFromPath, signInHref } from "./remoteCity";

describe("cityIdFromPath", () => {
  it("reads only city page addresses", () => {
    expect(cityIdFromPath(`/c/${CITY_ID}`)).toBe(CITY_ID);
    for (const path of ["/", "/c/", "/c/cty_123", `/c/${CITY_ID}/x`, `/x/${CITY_ID}`]) {
      expect(cityIdFromPath(path)).toBeNull();
    }
  });
});

describe("signInHref", () => {
  it("comes back to the city after signing in", () => {
    expect(signInHref(CITY_ID)).toBe(`/v1/auth/github/login?next=/c/${CITY_ID}`);
  });
});
