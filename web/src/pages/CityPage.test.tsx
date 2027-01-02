import { act, fireEvent, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { getLastLogPayload, logger } from "../lib/logger";
import { createQueryClient } from "../queries/queryClient";
import { cityQuery } from "../queries/syncServer";
import { CITY_ID, fakeServer } from "../test/cityApi";
import { FakeSocket } from "../test/fakeSocket";
import { renderWithQuery } from "../test/renderWithQuery";
import { CityPage } from "./CityPage";

const drawn = vi.hoisted(() => ({ snapshots: [] as unknown[] }));

vi.mock("../scene/CityCanvas", () => ({
  CityCanvas: ({
    snapshot,
    onPick,
    presence,
  }: {
    snapshot: { buildings: { id: string }[] };
    onPick?: (id: string) => void;
    presence?: {
      teammates: readonly { username: string }[];
      onMove?: (to: { pos: { x: number; z: number } }) => void;
    };
  }) => {
    drawn.snapshots.push(snapshot);
    return (
      <>
        <button type="button" data-testid="city-canvas" onClick={() => onPick?.("b_2")}>
          {snapshot.buildings.length} built
        </button>
        <button type="button" onClick={() => presence?.onMove?.({ pos: { x: 7, z: 8 } })}>
          point
        </button>
        <output data-testid="drawn">{presence?.teammates.map((t) => t.username).join(",")}</output>
      </>
    );
  },
}));

vi.mock("../scene/renderer/detect", () => ({
  detectRendererBackend: () => Promise.resolve({ renderer: "webgl2", reason: "test" }),
}));

function open(overrides: Parameters<typeof fakeServer>[0] = {}, client = createQueryClient()) {
  const fake = fakeServer(overrides);
  vi.stubGlobal("fetch", fake.fetch);
  FakeSocket.all = [];
  vi.stubGlobal("WebSocket", FakeSocket);
  renderWithQuery(<CityPage cityId={CITY_ID} />, client);
  return fake.server;
}

afterEach(() => {
  drawn.snapshots = [];
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

describe("CityPage", () => {
  it("shows a public city to anyone, marked Self-Reported and read-only", async () => {
    const info = vi.spyOn(logger, "info");
    open();
    expect(await screen.findByRole("heading", { name: "shop" })).toBeInTheDocument();
    expect(screen.getByText("Self-Reported")).toBeInTheDocument();
    expect(await screen.findByTestId("city-canvas")).toHaveTextContent("2 built");
    expect(screen.queryByRole("button", { name: /make/i })).not.toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Sign in" })).toHaveAttribute(
      "href",
      `/v1/auth/github/login?next=/c/${CITY_ID}`,
    );
    await waitFor(() => {
      expect(info).toHaveBeenCalledWith(
        "city_page.rendered",
        expect.objectContaining({
          city_id: CITY_ID,
          renderer: "webgl2",
          verification: "self_reported",
        }),
      );
    });
    expect(info).toHaveBeenCalledWith("city_page.loaded", expect.anything());
    expect(JSON.stringify(getLastLogPayload())).not.toContain("core/pay.go");
  });

  it("inspects the building that was picked", async () => {
    open();
    fireEvent.click(await screen.findByTestId("city-canvas"));
    const inspector = screen.getByRole("complementary", { name: "building" });
    expect(inspector).toHaveTextContent("core/tax.go");
    expect(inspector).toHaveTextContent("42");
    expect(inspector).toHaveTextContent("1200");
    fireEvent.click(screen.getByRole("button", { name: "Close" }));
    expect(screen.queryByRole("complementary")).not.toBeInTheDocument();
  });

  it.each([
    [401, "This city is private"],
    [403, "You do not have access to this city"],
    [404, "There is no city at this address"],
  ])("refuses with a %i without naming the city", async (status, title) => {
    open({ status });
    expect(await screen.findByRole("heading", { name: title })).toBeInTheDocument();
    expect(document.body.textContent).not.toContain("shop");
    expect(screen.queryByTestId("city-canvas")).not.toBeInTheDocument();
    expect(screen.queryByRole("link", { name: "Sign in with GitHub" }) !== null).toBe(
      status === 401,
    );
  });

  it("lets the owner share the city after a warning, and take it back", async () => {
    const server = open({ role: "owner", user: "octocat", visibility: "private" });
    fireEvent.click(await screen.findByRole("button", { name: "Make public" }));
    expect(screen.getByText(/anyone with the link/i)).toBeInTheDocument();
    expect(server.visibility).toBe("private");
    fireEvent.click(screen.getByRole("button", { name: "Yes, make public" }));
    fireEvent.click(await screen.findByRole("button", { name: "Make private" }));
    await waitFor(() => {
      expect(server.visibility).toBe("private");
    });
    expect(await screen.findByRole("button", { name: "Make public" })).toBeInTheDocument();
    expect(server.calls.filter((c) => c.method === "PATCH").map((c) => c.body)).toEqual([
      '{"visibility":"public"}',
      '{"visibility":"private"}',
    ]);
  });

  it("says so when sharing fails", async () => {
    const server = open({ role: "owner", user: "octocat", visibility: "private" });
    fireEvent.click(await screen.findByRole("button", { name: "Make public" }));
    server.status = 500;
    fireEvent.click(screen.getByRole("button", { name: "Yes, make public" }));
    expect(await screen.findByRole("alert")).toHaveTextContent("could not be changed");
  });

  it("signs out and looks again", async () => {
    const server = open({ user: "octocat" });
    expect(await screen.findByText("octocat")).toBeInTheDocument();
    server.status = 401;
    fireEvent.click(screen.getByRole("button", { name: "Sign out" }));
    expect(
      await screen.findByRole("heading", { name: "This city is private" }),
    ).toBeInTheDocument();
  });

  it("offers to try again when the server fails", async () => {
    const server = open({ status: 500 });
    const retry = await screen.findByRole("button", { name: "Try again" });
    server.status = 200;
    fireEvent.click(retry);
    expect(await screen.findByRole("heading", { name: "shop" })).toBeInTheDocument();
  });

  it("shows a member who else is there, and tells them where this user is", async () => {
    open({ role: "viewer", user: "octocat", visibility: "private" });
    await waitFor(() => {
      expect(FakeSocket.all).toHaveLength(1);
    });
    const socket = FakeSocket.last;
    expect(socket.url).toBe(`ws://${window.location.host}/v1/cities/${CITY_ID}/ws`);
    act(() => {
      socket.open();
      socket.receive({
        type: "presence.state",
        sessionId: "s1",
        userId: "usr_hubot",
        username: "hubot",
        avatarUrl: "https://avatars.test/hubot",
      });
    });
    expect(screen.getByRole("list", { name: "also here" })).toHaveTextContent("hubot");
    expect(screen.getByTestId("drawn")).toHaveTextContent("hubot");

    fireEvent.click(screen.getByRole("button", { name: "point" }));
    fireEvent.click(screen.getByTestId("city-canvas"));
    await waitFor(() => {
      expect(socket.sent.at(-1)).toEqual({
        type: "presence.update",
        pos: { x: 7, z: 8 },
        focusedBuildingId: "b_2",
      });
    });
    fireEvent.click(screen.getByRole("button", { name: "Close" }));
    await waitFor(() => {
      expect(socket.sent.at(-1)).toEqual({ type: "presence.update", pos: { x: 7, z: 8 } });
    });
    act(() => {
      socket.receive({ type: "presence.leave", sessionId: "s1" });
    });
    expect(screen.queryByRole("list", { name: "also here" })).not.toBeInTheDocument();
  });

  it("stops showing a city once the server ends this user's access", async () => {
    const server = open({ role: "viewer", user: "octocat", visibility: "private" });
    await waitFor(() => {
      expect(FakeSocket.all).toHaveLength(1);
    });
    server.status = 403;
    act(() => {
      FakeSocket.last.open();
      FakeSocket.last.close(1008);
    });
    expect(
      await screen.findByRole("heading", { name: "You do not have access to this city" }),
    ).toBeInTheDocument();
    expect(screen.queryByTestId("city-canvas")).not.toBeInTheDocument();
  });

  it.each([
    ["a signed-in visitor", { user: "mona", role: "" }],
    ["someone signed out", { user: null, role: "" }],
  ])("opens no presence socket for %s", async (_who, as) => {
    open(as);
    await screen.findByTestId("city-canvas");
    await act(() => Promise.resolve());
    expect(FakeSocket.all).toHaveLength(0);
  });

  // The scene is rebuilt whenever the snapshot object changes.
  it("shares the city without rebuilding the scene", async () => {
    open({ role: "owner", user: "octocat", visibility: "private" });
    await screen.findByTestId("city-canvas");
    fireEvent.click(screen.getByRole("button", { name: "Make public" }));
    fireEvent.click(screen.getByRole("button", { name: "Yes, make public" }));
    await screen.findByRole("button", { name: "Make private" });
    expect(drawn.snapshots.at(-1)).toBe(drawn.snapshots[0]);
  });

  it("keeps nothing of a private city after signing out", async () => {
    const client = createQueryClient();
    const server = open({ role: "owner", user: "octocat", visibility: "private" }, client);
    await screen.findByRole("heading", { name: "shop" });
    const { queryKey } = cityQuery(CITY_ID);
    expect(client.getQueryData(queryKey)).toBeDefined();
    server.status = 401;
    fireEvent.click(screen.getByRole("button", { name: "Sign out" }));
    await screen.findByRole("heading", { name: "This city is private" });
    expect(client.getQueryData(queryKey)).toBeUndefined();
  });

  it("stops showing a city that may no longer be seen", async () => {
    const client = createQueryClient();
    const server = open({ role: "member", user: "hubot" }, client);
    await screen.findByRole("heading", { name: "shop" });
    server.status = 403;
    await act(() => client.refetchQueries());
    expect(
      await screen.findByRole("heading", { name: "You do not have access to this city" }),
    ).toBeInTheDocument();
    expect(screen.queryByTestId("city-canvas")).not.toBeInTheDocument();
  });
});
