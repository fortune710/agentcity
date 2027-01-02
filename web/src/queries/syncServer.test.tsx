import { useQuery } from "@tanstack/react-query";
import { act, renderHook, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { getLastLogPayload, logger } from "../lib/logger";
import { CITY_ID, fakeServer, type FakeServer } from "../test/cityApi";
import { queryWrapper } from "../test/renderWithQuery";
import { createQueryClient } from "./queryClient";
import { cityQuery, meQuery, useSetVisibility, useSignOut } from "./syncServer";

afterEach(() => {
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

function serve(overrides: Partial<FakeServer> = {}) {
  const fake = fakeServer(overrides);
  vi.stubGlobal("fetch", fake.fetch);
  return fake.server;
}

describe("cityQuery", () => {
  it("logs the load without naming a file", async () => {
    serve();
    const info = vi.spyOn(logger, "info");
    await createQueryClient().query(cityQuery(CITY_ID));
    expect(info).toHaveBeenCalledWith(
      "city_page.loaded",
      expect.objectContaining({ city_id: CITY_ID, visibility: "public", building_count: 2 }),
    );
    expect(JSON.stringify(getLastLogPayload())).not.toContain("core/pay.go");
  });

  it("logs a refused read with the city it was for", async () => {
    serve({ status: 403 });
    const warn = vi.spyOn(logger, "warn");
    await expect(createQueryClient().query(cityQuery(CITY_ID))).rejects.toThrow();
    expect(warn).toHaveBeenCalledWith("api.query_failed", {
      city_id: CITY_ID,
      query: "sync.city",
      status: 403,
    });
  });
});

describe("meQuery", () => {
  it("treats being signed out as an answer, not a failure", async () => {
    serve();
    const warn = vi.spyOn(logger, "warn");
    expect(await createQueryClient().query(meQuery)).toBeNull();
    expect(warn).not.toHaveBeenCalled();
  });
});

describe("useSetVisibility", () => {
  async function share(status = 200) {
    const server = serve({ role: "owner", visibility: "private" });
    const client = createQueryClient();
    const signedOut = vi.fn();
    const hook = renderHook(
      () => ({
        city: useQuery(cityQuery(CITY_ID)),
        visibility: useSetVisibility(CITY_ID, signedOut),
      }),
      { wrapper: queryWrapper(client) },
    );
    await waitFor(() => {
      expect(hook.result.current.city.data).toBeDefined();
    });
    const before = hook.result.current.city.data;
    server.status = status;
    act(() => {
      hook.result.current.visibility.mutate("public");
    });
    await waitFor(() => {
      expect(hook.result.current.visibility.isIdle).toBe(false);
      expect(hook.result.current.visibility.isPending).toBe(false);
    });
    return { hook, before, signedOut };
  }

  // The scene is rebuilt whenever the snapshot object changes.
  it("changes the cached city and leaves its snapshot alone", async () => {
    const { hook, before } = await share();
    await waitFor(() => {
      expect(hook.result.current.city.data?.visibility).toBe("public");
    });
    expect(hook.result.current.city.data?.snapshot).toBe(before?.snapshot);
  });

  it("says when the sign-in has ended", async () => {
    const { signedOut } = await share(401);
    expect(signedOut).toHaveBeenCalledTimes(1);
  });

  it("leaves the city alone and logs when the change fails", async () => {
    const warn = vi.spyOn(logger, "warn");
    const { hook, signedOut } = await share(500);
    expect(hook.result.current.visibility.isError).toBe(true);
    expect(hook.result.current.city.data?.visibility).toBe("private");
    expect(signedOut).not.toHaveBeenCalled();
    expect(warn).toHaveBeenCalledWith("api.mutation_failed", {
      mutation: "sync.visibility",
      status: 500,
    });
  });
});

describe("useSignOut", () => {
  it("looks again even when the server could not be told", async () => {
    vi.stubGlobal("fetch", () => Promise.reject(new TypeError("offline")));
    const done = vi.fn();
    const hook = renderHook(() => useSignOut(done), { wrapper: queryWrapper() });
    act(() => {
      hook.result.current.mutate();
    });
    await waitFor(() => {
      expect(done).toHaveBeenCalledTimes(1);
    });
  });
});
