import { describe, expect, it } from "vitest";
import { cityWsUrl, presenceUrl } from "./wsUrl";

describe("cityWsUrl", () => {
  it("connects to the same origin", () => {
    const page = { protocol: "http:", host: "127.0.0.1:4747", search: "" };
    expect(cityWsUrl(page)).toBe("ws://127.0.0.1:4747/ws");
  });

  it("uses wss on https pages", () => {
    const page = { protocol: "https:", host: "city.example", search: "?demo=1" };
    expect(cityWsUrl(page)).toBe("wss://city.example/ws");
  });

  it("asks for the city named in the page address", () => {
    const page = {
      protocol: "http:",
      host: "localhost:4747",
      search: "?renderer=webgl2&city=a%26b",
    };
    expect(cityWsUrl(page)).toBe("ws://localhost:4747/ws?city=a%26b");
  });
});

describe("presenceUrl", () => {
  it("follows the page's security", () => {
    const page = { protocol: "https:", host: "city.test", search: "" };
    expect(presenceUrl(page, "cty_1")).toBe("wss://city.test/v1/cities/cty_1/ws");
    expect(presenceUrl({ ...page, protocol: "http:" }, "cty_1")).toMatch(/^ws:/);
  });
});
