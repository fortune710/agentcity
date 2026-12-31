import { render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { DEMO_CITY_SNAPSHOT } from "./sceneModel";

vi.mock("@react-three/fiber", () => ({
  Canvas: ({ children }: { children?: React.ReactNode }) => (
    <div data-testid="r3f-canvas">{children}</div>
  ),
  useFrame: (cb: (state: unknown, dt: number) => void) => {
    cb({ clock: { elapsedTime: 0.016 } }, 0.016);
  },
  useThree: (
    sel?: (state: {
      camera: { position: { length: () => number } };
      gl: {
        shadowMap: { enabled: boolean; type: number };
        setRenderTarget?: (target: unknown) => void;
      };
      scene: object;
      size: { width: number; height: number };
    }) => unknown,
  ) => {
    const state = {
      camera: { position: { length: () => 40 } },
      gl: { shadowMap: { enabled: false, type: 0 } },
      scene: {},
      size: { width: 320, height: 180 },
    };
    return typeof sel === "function" ? sel(state) : state;
  },
}));

vi.mock("../../state/clientLogger", () => ({
  logSceneInitialized: vi.fn().mockResolvedValue(undefined),
  logEffectsInitialized: vi.fn().mockResolvedValue(undefined),
  logShaderError: vi.fn().mockResolvedValue(undefined),
}));

import { logEffectsInitialized } from "../../state/clientLogger";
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

  it("emits renderer.effects_initialized after the WebGL 2.0 effects mount", async () => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue({ ok: true, status: 202 }));
    render(<WebGL2Scene snapshot={DEMO_CITY_SNAPSHOT} />);
    await vi.waitFor(() => {
      expect(logEffectsInitialized).toHaveBeenCalled();
    });
    const fields = vi.mocked(logEffectsInitialized).mock.calls[0]?.[0];
    expect(fields?.renderer).toBe("webgl2");
    expect(fields?.tilt_shift).toBe(true);
    expect(fields?.soft_shadows).toBe(true);
    expect(fields?.water).toBe(true);
    expect(fields?.particles).toBe(true);
    expect(typeof fields?.particle_cap).toBe("number");
  });
});
