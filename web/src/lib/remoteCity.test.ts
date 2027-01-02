import { afterEach, describe, expect, it, vi } from "vitest";
import { CITY_ID, fakeServer } from "../test/cityApi";
import { cityIdFromPath, loadCity } from "./remoteCity";

afterEach(() => {
  vi.unstubAllGlobals();
});

describe("cityIdFromPath", () => {
  it("reads only city page addresses", () => {
    expect(cityIdFromPath(`/c/${CITY_ID}`)).toBe(CITY_ID);
    for (const path of ["/", "/c/", "/c/cty_123", `/c/${CITY_ID}/x`, `/x/${CITY_ID}`]) {
      expect(cityIdFromPath(path)).toBeNull();
    }
  });
});

describe("loadCity", () => {
  it("puts the outline and every page together", async () => {
    const { server, fetch } = fakeServer();
    vi.stubGlobal("fetch", fetch);
    const load = await loadCity(CITY_ID);
    if (load.status !== "ok") throw new Error(load.status);
    expect(load.city.name).toBe("shop");
    expect(load.city.snapshot.districts?.map((d) => d.path)).toEqual(["core"]);
    expect(load.city.snapshot.buildings).toEqual([
      expect.objectContaining({ id: "b_1", path: "core/pay.go", loc: 42, language: "go" }),
      expect.objectContaining({ id: "b_2", path: "core/tax.go" }),
    ]);
    expect(load.city.bytes.b_1).toBe(1200);
    expect(server.calls.map((c) => c.path)).toEqual([
      `/v1/cities/${CITY_ID}?buildings=none`,
      `/v1/cities/${CITY_ID}/buildings?after=`,
      `/v1/cities/${CITY_ID}/buildings?after=b_1`,
    ]);
  });

  // A file that moved folders keeps its id and leaves an empty lot behind.
  it("keeps a file's size when its old lot has the same id", async () => {
    const { fetch } = fakeServer();
    vi.stubGlobal("fetch", async (input: string) => {
      const res = await fetch(input);
      if (!input.endsWith("after=b_1")) return res;
      const page = (await res.json()) as { buildings: Record<string, object> };
      page.buildings["b_1.0"] = {
        ...page.buildings.b_2,
        id: "b_1",
        path: null,
        lotStatus: "empty",
        metrics: { loc: 0, bytes: 0, language: "", tier: "" },
      };
      return new Response(JSON.stringify(page));
    });
    const load = await loadCity(CITY_ID);
    if (load.status !== "ok") throw new Error(load.status);
    expect(load.city.bytes.b_1).toBe(1200);
  });

  it("starts again when the city changes between pages", async () => {
    let changed = false;
    const { server, fetch } = fakeServer({
      onPage: (after) => {
        if (after === "b_1" && !changed) {
          changed = true;
          server.version = 4;
        }
      },
    });
    vi.stubGlobal("fetch", fetch);
    const load = await loadCity(CITY_ID);
    if (load.status !== "ok") throw new Error(load.status);
    expect(load.city.version).toBe(4);
    expect(load.city.snapshot.buildings).toHaveLength(2);
  });

  it("gives up on a city that never holds still", async () => {
    const { server, fetch } = fakeServer({
      onPage: () => {
        server.version += 1;
      },
    });
    vi.stubGlobal("fetch", fetch);
    expect((await loadCity(CITY_ID)).status).toBe("error");
  });

  it.each([401, 403, 404] as const)("reports a %i as a refusal", async (code) => {
    const { fetch } = fakeServer({ status: code });
    vi.stubGlobal("fetch", fetch);
    expect(await loadCity(CITY_ID)).toEqual({ status: "denied", code });
  });

  it("reports a server that fails or cannot be reached", async () => {
    vi.stubGlobal("fetch", fakeServer({ status: 500 }).fetch);
    expect((await loadCity(CITY_ID)).status).toBe("error");
    vi.stubGlobal("fetch", () => Promise.reject(new TypeError("offline")));
    expect((await loadCity(CITY_ID)).status).toBe("error");
  });
});
