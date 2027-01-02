import { screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { DEMO_CITY_SNAPSHOT } from "./scene/webgl2/sceneModel";
import type { ReactElement } from "react";

const sceneRecords = vi.hoisted(() => ({ snapshots: [] as unknown[] }));

vi.mock("./scene/webgl2/WebGL2Scene", () => ({
  WebGL2Scene: ({
    snapshot,
    tests,
    construction,
  }: {
    snapshot: { buildings: { id: string }[]; name?: string };
    tests?: Record<string, { status: string; previous: string | null }>;
    construction?: {
      cranes: object;
      growth: object;
      lamps: string[];
      trucks: { to: string | null }[];
    };
  }) => {
    sceneRecords.snapshots.push(snapshot);
    return (
      <div
        data-testid="webgl2-scene"
        data-buildings={String(snapshot.buildings.length)}
        data-cranes={Object.keys(construction?.cranes ?? {}).join(",")}
        data-growth={Object.keys(construction?.growth ?? {}).join(",")}
        data-lamps={construction?.lamps.join(",")}
        data-trucks={construction?.trucks.map((truck) => truck.to ?? "depot").join(",")}
        data-test-status={tests?.b_demo_000?.status}
        data-test-previous={tests?.b_demo_000?.previous}
        data-test-previous-2={tests?.b_demo_001?.previous}
      >
        webgl2 city
      </div>
    );
  },
}));

vi.mock("./scene/WebGPUCanvas", () => ({
  WebGPUCanvas: ({ children }: { children?: React.ReactNode }) => (
    <div data-testid="webgpu-canvas">{children}</div>
  ),
}));

/** Imported afresh each time: a test that resets the modules gets a new query library too. */
async function render(ui: ReactElement) {
  const { renderWithQuery } = await import("./test/renderWithQuery");
  const { act } = await import("@testing-library/react");
  const view = renderWithQuery(ui);
  // Let the settings read land inside act, before a test takes over the timers.
  await act(() => new Promise((resolve) => setTimeout(resolve, 10)));
  return view;
}

class FakeSocket {
  static instances: FakeSocket[] = [];
  url: string;
  onopen: ((ev: Event) => void) | null = null;
  onmessage: ((ev: MessageEvent) => void) | null = null;
  onclose: ((ev: CloseEvent) => void) | null = null;
  constructor(url: string) {
    this.url = url;
    FakeSocket.instances.push(this);
    queueMicrotask(() => {
      this.onopen?.(new Event("open"));
    });
  }
  send(): void {
    return undefined;
  }
  close(): void {
    this.onclose?.(new CloseEvent("close"));
  }
}

describe("App city rendering", () => {
  afterEach(() => {
    FakeSocket.instances = [];
    sceneRecords.snapshots = [];
    vi.restoreAllMocks();
    vi.unstubAllGlobals();
    vi.useRealTimers();
    // @ts-expect-error test cleanup for optional WebGPU probe
    delete navigator.gpu;
    window.history.replaceState({}, "", "/");
  });

  it("mounts the WebGL2 city from the WS snapshot when renderer=webgl2", async () => {
    window.history.replaceState({}, "", "/?renderer=webgl2");
    vi.stubGlobal("WebSocket", FakeSocket);
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue({ ok: true, status: 202 }));

    const { App } = await import("./App");
    await render(<App />);

    await waitFor(() => {
      expect(FakeSocket.instances.length).toBeGreaterThan(0);
    });
    const sock = FakeSocket.instances.at(-1);
    expect(sock).toBeDefined();
    const { act } = await import("@testing-library/react");
    act(() => {
      sock?.onmessage?.({
        data: JSON.stringify({
          type: "city.snapshot",
          seq: 1,
          snapshotSeq: 1,
          payload: DEMO_CITY_SNAPSHOT,
        }),
      } as MessageEvent);
    });

    await waitFor(() => {
      expect(screen.getByTestId("webgl2-scene")).toHaveAttribute(
        "data-buildings",
        String(DEMO_CITY_SNAPSHOT.buildings.length),
      );
    });
    expect(screen.getByLabelText("city hud")).toHaveTextContent(
      `${String(DEMO_CITY_SNAPSHOT.buildings.length)} buildings`,
    );
    expect(screen.getByTestId("renderer-badge")).toHaveTextContent("WebGL2");
    expect(screen.queryByTestId("placeholder-box")).not.toBeInTheDocument();
  });

  it("shows extinguishing before the passing flag for a live test result", async () => {
    window.history.replaceState({}, "", "/?renderer=webgl2");
    vi.stubGlobal("WebSocket", FakeSocket);
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue({ ok: true, status: 202 }));
    const { App } = await import("./App");
    const { act } = await import("@testing-library/react");
    await render(<App />);
    await waitFor(() => {
      expect(screen.getByTestId("webgl2-scene")).toBeInTheDocument();
    });
    const sock = FakeSocket.instances.at(-1);
    expect(sock).toBeDefined();
    vi.useFakeTimers();
    let now = 0;
    vi.spyOn(performance, "now").mockImplementation(() => now);
    act(() => {
      sock?.onmessage?.({
        data: JSON.stringify({ type: "city.snapshot", seq: 1, payload: DEMO_CITY_SNAPSHOT }),
      } as MessageEvent);
      sock?.onmessage?.({
        data: JSON.stringify({
          type: "building.test",
          seq: 2,
          payload: { buildingId: "b_demo_000", status: "pass", previous: "fail" },
        }),
      } as MessageEvent);
    });
    expect(screen.getByTestId("webgl2-scene")).toHaveAttribute("data-test-previous", "fail");
    act(() => {
      now = 500;
      vi.advanceTimersByTime(500);
      sock?.onmessage?.({
        data: JSON.stringify({ type: "city.snapshot", seq: 3, payload: DEMO_CITY_SNAPSHOT }),
      } as MessageEvent);
    });
    expect(screen.getByTestId("webgl2-scene")).toHaveAttribute("data-test-previous", "fail");
    const beforePhaseChange = sceneRecords.snapshots.at(-1);
    act(() => {
      now = 1000;
      vi.advanceTimersByTime(500);
    });
    expect(screen.getByTestId("webgl2-scene")).toHaveAttribute("data-test-previous", "pass");
    expect(sceneRecords.snapshots.at(-1)).toBe(beforePhaseChange);
    act(() => {
      now = 1500;
      vi.advanceTimersByTime(500);
    });
    expect(screen.getByTestId("webgl2-scene")).toHaveAttribute("data-test-status", "pass");
    expect(screen.getByTestId("webgl2-scene")).toHaveAttribute("data-test-previous", "pass");
    await act(async () => {
      sock?.close();
      vi.advanceTimersByTime(500);
      await Promise.resolve();
      FakeSocket.instances.at(-1)?.onmessage?.({
        data: JSON.stringify({ type: "city.snapshot", seq: 1, payload: DEMO_CITY_SNAPSHOT }),
      } as MessageEvent);
    });
    expect(screen.getByTestId("webgl2-scene")).toHaveAttribute("data-test-previous", "pass");
    act(() => {
      const reconnected = FakeSocket.instances.at(-1);
      reconnected?.onmessage?.({
        data: JSON.stringify({
          type: "building.test",
          seq: 2,
          payload: { buildingId: "b_demo_000", status: "fail", previous: "pass" },
        }),
      } as MessageEvent);
      reconnected?.onmessage?.({
        data: JSON.stringify({
          type: "city.snapshot",
          seq: 3,
          payload: { ...DEMO_CITY_SNAPSHOT, cityId: "another-city" },
        }),
      } as MessageEvent);
    });
    expect(screen.getByTestId("webgl2-scene")).not.toHaveAttribute("data-test-status");
  });

  it("does not charge a newly arriving test for elapsed time before it arrived", async () => {
    window.history.replaceState({}, "", "/?renderer=webgl2");
    vi.stubGlobal("WebSocket", FakeSocket);
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue({ ok: true, status: 202 }));
    const { App } = await import("./App");
    const { act } = await import("@testing-library/react");
    await render(<App />);
    await waitFor(() => {
      expect(screen.getByTestId("webgl2-scene")).toBeInTheDocument();
    });
    const sock = FakeSocket.instances.at(-1);
    vi.useFakeTimers();
    let now = 0;
    vi.spyOn(performance, "now").mockImplementation(() => now);
    act(() => {
      sock?.onmessage?.({
        data: JSON.stringify({ type: "city.snapshot", seq: 1, payload: DEMO_CITY_SNAPSHOT }),
      } as MessageEvent);
      sock?.onmessage?.({
        data: JSON.stringify({
          type: "building.test",
          seq: 2,
          payload: { buildingId: "b_demo_000", status: "pass", previous: "fail" },
        }),
      } as MessageEvent);
      now = 900;
      sock?.onmessage?.({
        data: JSON.stringify({
          type: "building.test",
          seq: 3,
          payload: { buildingId: "b_demo_001", status: "pass", previous: "fail" },
        }),
      } as MessageEvent);
      now = 1000;
      vi.advanceTimersByTime(50);
    });
    expect(screen.getByTestId("webgl2-scene")).toHaveAttribute("data-test-previous", "pass");
    expect(screen.getByTestId("webgl2-scene")).toHaveAttribute("data-test-previous-2", "fail");
  });

  it("loads the 5,000-building benchmark fixture from ?benchmark=5000", async () => {
    window.history.replaceState({}, "", "/?renderer=webgl2&benchmark=5000");
    vi.stubGlobal("WebSocket", FakeSocket);
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue({ ok: true, status: 202 }));
    vi.resetModules();
    const { App } = await import("./App");
    await render(<App />);
    await waitFor(() => {
      expect(screen.getByTestId("webgl2-scene")).toHaveAttribute("data-buildings", "5000");
    });
    expect(screen.getByLabelText("city hud")).toHaveTextContent("5000 buildings");
    expect(screen.getByTestId("quality-badge")).toBeInTheDocument();
  });

  it("omits the quality badge on the WebGPU path that ignores quality tiers", async () => {
    window.history.replaceState({}, "", "/?renderer=webgpu&quality=low");
    vi.stubGlobal("WebSocket", FakeSocket);
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue({ ok: true, status: 202 }));
    Object.defineProperty(navigator, "gpu", {
      configurable: true,
      value: { requestAdapter: () => Promise.resolve({}) },
    });
    vi.resetModules();
    const { App } = await import("./App");
    await render(<App />);
    await waitFor(() => {
      expect(screen.getByTestId("renderer-badge")).toHaveTextContent("WebGPU");
    });
    expect(screen.queryByTestId("quality-badge")).not.toBeInTheDocument();
  });

  it("drives cranes and floor growth from live agent events", async () => {
    window.history.replaceState({}, "", "/?renderer=webgl2");
    vi.stubGlobal("WebSocket", FakeSocket);
    const fetchSpy = vi.fn().mockResolvedValue({ ok: true, status: 202 });
    vi.stubGlobal("fetch", fetchSpy);
    const { App } = await import("./App");
    const { act } = await import("@testing-library/react");
    await render(<App />);
    await waitFor(() => {
      expect(screen.getByTestId("webgl2-scene")).toBeInTheDocument();
    });
    const sock = FakeSocket.instances.at(-1);
    vi.useFakeTimers();
    let now = 0;
    vi.spyOn(performance, "now").mockImplementation(() => now);
    const send = (type: string, seq: number, payload: unknown) => {
      act(() => {
        sock?.onmessage?.({ data: JSON.stringify({ type, seq, payload }) } as MessageEvent);
      });
    };
    const tick = (ms: number) => {
      act(() => {
        now += ms;
        vi.advanceTimersByTime(ms);
      });
    };
    const scene = () => screen.getByTestId("webgl2-scene");

    send("city.snapshot", 1, DEMO_CITY_SNAPSHOT);
    send("agent.intent", 2, { sessionId: "s1", buildingId: "b_demo_000" });
    tick(400);
    expect(scene()).toHaveAttribute("data-cranes", "b_demo_000");
    expect(scene()).toHaveAttribute("data-trucks", "b_demo_000");

    send("building.updated", 3, { buildingId: "b_demo_000", newLoc: 900, tier: "tower" });
    send("building.updated", 4, { buildingId: "b_demo_000", newLoc: 950, tier: "tower" });
    send("building.updated", 5, { buildingId: "b_demo_000", newLoc: 990, tier: "tower" });
    expect(scene()).toHaveAttribute("data-growth", "b_demo_000");
    send("agent.edited", 6, { sessionId: "s1", buildingId: "b_demo_000" });
    send("agent.testing", 7, { sessionId: "s1" });
    expect(scene()).toHaveAttribute("data-lamps", "b_demo_000");
    tick(3000);
    expect(scene()).toHaveAttribute("data-trucks", "b_demo_000");
    send("agent.idle", 8, { sessionId: "s1" });
    expect(scene()).toHaveAttribute("data-trucks", "depot");
    tick(3000);
    expect(scene()).toHaveAttribute("data-cranes", "");
    expect(scene()).toHaveAttribute("data-growth", "");
    expect(scene()).toHaveAttribute("data-trucks", "");
    expect(fetchSpy).toHaveBeenCalledWith(
      "/api/client-logs",
      expect.objectContaining({
        body: expect.stringContaining('"event":"work_truck.departed"') as string,
      }),
    );
    expect(fetchSpy).toHaveBeenCalledWith(
      "/api/client-logs",
      expect.objectContaining({
        body: expect.stringContaining('"event":"anim_queue.coalesced"') as string,
      }),
    );
  });
});
