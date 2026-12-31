import { render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { DEMO_CITY_SNAPSHOT } from "./scene/webgl2/sceneModel";

vi.mock("./scene/webgl2/WebGL2Scene", () => ({
  WebGL2Scene: ({ snapshot }: { snapshot: { buildings: { id: string }[]; name?: string } }) => (
    <div data-testid="webgl2-scene" data-buildings={String(snapshot.buildings.length)}>
      webgl2 city
    </div>
  ),
}));

vi.mock("./scene/WebGPUCanvas", () => ({
  WebGPUCanvas: ({ children }: { children?: React.ReactNode }) => (
    <div data-testid="webgpu-canvas">{children}</div>
  ),
}));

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
    vi.unstubAllGlobals();
    // @ts-expect-error test cleanup for optional WebGPU probe
    delete navigator.gpu;
    window.history.replaceState({}, "", "/");
  });

  it("mounts the WebGL2 city from the WS snapshot when renderer=webgl2", async () => {
    window.history.replaceState({}, "", "/?renderer=webgl2");
    vi.stubGlobal("WebSocket", FakeSocket);
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue({ ok: true, status: 202 }));

    const { App } = await import("./App");
    render(<App />);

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

  it("loads the 5,000-building benchmark fixture from ?benchmark=5000", async () => {
    window.history.replaceState({}, "", "/?renderer=webgl2&benchmark=5000");
    vi.stubGlobal("WebSocket", FakeSocket);
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue({ ok: true, status: 202 }));
    vi.resetModules();
    const { App } = await import("./App");
    render(<App />);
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
    render(<App />);
    await waitFor(() => {
      expect(screen.getByTestId("renderer-badge")).toHaveTextContent("WebGPU");
    });
    expect(screen.queryByTestId("quality-badge")).not.toBeInTheDocument();
  });
});
