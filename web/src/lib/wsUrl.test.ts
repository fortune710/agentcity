import { describe, expect, it } from "vitest";
import { cityWsUrl } from "./wsUrl";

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
