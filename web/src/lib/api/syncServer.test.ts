import { afterEach, describe, expect, it, vi } from "vitest";
import { CITY_ID, fakeServer } from "../../test/cityApi";
import { getCity, getMe, patchVisibility, postLogout } from "./syncServer";

afterEach(() => {
  vi.unstubAllGlobals();
});

describe("getCity", () => {
  it("puts the outline and every page together", async () => {
    const { server, fetch } = fakeServer();
    vi.stubGlobal("fetch", fetch);
    const city = await getCity(CITY_ID);
    expect(city.name).toBe("shop");
    expect(city.snapshot.cityId).toBe(CITY_ID);
    expect(city.snapshot.districts?.map((d) => d.path)).toEqual(["core"]);
    expect(city.snapshot.buildings).toEqual([
      expect.objectContaining({ id: "b_1", path: "core/pay.go", loc: 42, language: "go" }),
      expect.objectContaining({ id: "b_2", path: "core/tax.go" }),
    ]);
    expect(city.bytes.b_1).toBe(1200);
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
    expect((await getCity(CITY_ID)).bytes.b_1).toBe(1200);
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
    const city = await getCity(CITY_ID);
    expect(city.version).toBe(4);
    expect(city.snapshot.buildings).toHaveLength(2);
  });

  it("gives up on a city that never holds still", async () => {
    const { server, fetch } = fakeServer({
      onPage: () => {
        server.version += 1;
      },
    });
    vi.stubGlobal("fetch", fetch);
    await expect(getCity(CITY_ID)).rejects.toThrow("changed");
  });

  it.each([401, 403, 404, 500])("fails with the server's %i", async (status) => {
    vi.stubGlobal("fetch", fakeServer({ status }).fetch);
    await expect(getCity(CITY_ID)).rejects.toMatchObject({ name: "ApiError", status });
  });
});

describe("getMe", () => {
  it("names who is signed in, and says null for nobody", async () => {
    vi.stubGlobal("fetch", fakeServer({ user: "octocat" }).fetch);
    expect(await getMe()).toBe("octocat");
    vi.stubGlobal("fetch", fakeServer().fetch);
    expect(await getMe()).toBeNull();
  });

  it("does not take a broken server for a signed-out user", async () => {
    vi.stubGlobal("fetch", () => Promise.resolve(new Response("", { status: 502 })));
    await expect(getMe()).rejects.toMatchObject({ status: 502 });
  });
});

describe("patchVisibility and postLogout", () => {
  it("send the change", async () => {
    const { server, fetch } = fakeServer({ user: "octocat" });
    vi.stubGlobal("fetch", fetch);
    await patchVisibility(CITY_ID, "private");
    await postLogout();
    expect(server.visibility).toBe("private");
    expect(server.user).toBeNull();
    expect(server.calls.map((c) => `${c.method} ${c.path}`)).toEqual([
      `PATCH /v1/cities/${CITY_ID}/visibility`,
      "POST /v1/auth/logout",
    ]);
  });

  it("fail when the server says no", async () => {
    vi.stubGlobal("fetch", fakeServer({ status: 403 }).fetch);
    await expect(patchVisibility(CITY_ID, "public")).rejects.toMatchObject({ status: 403 });
  });
});
