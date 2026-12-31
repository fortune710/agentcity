import { render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { DEMO_CITY_SNAPSHOT } from "./sceneModel";

vi.mock("@react-three/fiber", () => ({
  Canvas: ({ children }: { children?: React.ReactNode }) => (
    <div data-testid="r3f-canvas">{children}</div>
  ),
  useFrame: (cb: (state: unknown, dt: number) => void) => {
    cb({}, 0.016);
  },
  useThree: (sel: (state: { camera: { position: { length: () => number } } }) => unknown) =>
    sel({ camera: { position: { length: () => 40 } } }),
}));

vi.mock("../../state/clientLogger", () => ({
  logSceneInitialized: vi.fn().mockResolvedValue(undefined),
}));

import { WebGL2Scene } from "./WebGL2Scene";

describe("WebGL2Scene", () => {
  it("mounts instanced city geometry from a snapshot", () => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue({ ok: true, status: 202 }));
    render(
      <WebGL2Scene
        snapshot={DEMO_CITY_SNAPSHOT}
        tests={{
          b_go_main: { status: "fail", previous: "pass", staleSinceEdit: false },
        }}
      />,
    );
    expect(screen.getByTestId("r3f-canvas")).toBeInTheDocument();
  });
});
