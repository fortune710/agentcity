/** A stand-in for the sync server's city page routes. */

export const CITY_ID = "cty_0123456789abcdef01234567";

export interface FakeServer {
  status: number;
  role: string;
  visibility: "private" | "public";
  user: string | null;
  version: number;
  /** Runs before each page of buildings, to change the city mid-read. */
  onPage: (after: string) => void;
  calls: { method: string; path: string; body: string }[];
}

const building = (id: string, path: string) => ({
  id,
  path,
  districtId: "dst_core",
  pos: { x: 0, z: 0 },
  footprint: { w: 1, d: 1 },
  lotStatus: "occupied",
  metrics: { loc: 42, bytes: 1200, language: "go", tier: "house" },
});

const pages: Record<string, { buildings: Record<string, unknown>; next: string }> = {
  "": { buildings: { b_1: building("b_1", "core/pay.go") }, next: "b_1" },
  b_1: { buildings: { b_2: building("b_2", "core/tax.go") }, next: "" },
};

function json(status: number, body: unknown): Response {
  return new Response(status === 204 ? null : JSON.stringify(body), { status });
}

export function fakeServer(overrides: Partial<FakeServer> = {}): {
  server: FakeServer;
  fetch: (input: RequestInfo | URL, init?: RequestInit) => Promise<Response>;
} {
  const server: FakeServer = {
    status: 200,
    role: "",
    visibility: "public",
    user: null,
    version: 3,
    onPage: () => undefined,
    calls: [],
    ...overrides,
  };
  const answer = (method: string, url: URL, body: string): Response => {
    if (url.pathname === "/v1/auth/me") {
      return server.user ? json(200, { username: server.user, avatarUrl: "" }) : json(401, {});
    }
    if (url.pathname === "/v1/auth/logout") {
      server.user = null;
      return json(204, null);
    }
    if (server.status !== 200) return json(server.status, { error: { message: "no" } });
    if (url.pathname === `/v1/cities/${CITY_ID}/visibility` && method === "PATCH") {
      server.visibility = (JSON.parse(body) as { visibility: "private" | "public" }).visibility;
      return json(200, { visibility: server.visibility });
    }
    if (url.pathname === `/v1/cities/${CITY_ID}/buildings`) {
      const after = url.searchParams.get("after") ?? "";
      server.onPage(after);
      return json(200, { version: server.version, ...pages[after] });
    }
    return json(200, {
      name: "shop",
      visibility: server.visibility,
      verification: "self_reported",
      role: server.role,
      version: server.version,
      document: {
        grid: { unit: 1, roadWidth: 2 },
        districts: {
          dst_core: { id: "dst_core", path: "core", bounds: { x: 0, z: 0, w: 8, d: 8 } },
        },
      },
    });
  };
  return {
    server,
    fetch: (input, init) => {
      const url = new URL(input instanceof Request ? input.url : input, "http://city.test");
      const method = init?.method ?? "GET";
      const body = typeof init?.body === "string" ? init.body : "";
      server.calls.push({ method, path: url.pathname + url.search, body });
      return Promise.resolve(answer(method, url, body));
    },
  };
}
