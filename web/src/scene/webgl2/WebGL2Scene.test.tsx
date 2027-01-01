import { render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { resolveTestVisual } from "../testEffects";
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
      camera: {
        position: { x: number; y: number; z: number; length: () => number; set: () => void };
        lookAt: () => void;
        updateProjectionMatrix: () => void;
        isOrthographicCamera: boolean;
        zoom: number;
      };
      gl: {
        info: { render: { calls: number } };
        shadowMap: { enabled: boolean; type: number };
        debug: Record<string, unknown>;
      };
      scene: object;
      size: { width: number; height: number };
    }) => unknown,
  ) => {
    const state = {
      camera: {
        position: { x: 24, y: 40, z: 8, length: () => 40, set: () => undefined },
        lookAt: () => undefined,
        updateProjectionMatrix: () => undefined,
        isOrthographicCamera: true,
        zoom: 14,
      },
      gl: {
        info: { render: { calls: 8 } },
        shadowMap: { enabled: false, type: 0 },
        debug: {},
      },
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
  logQualitySteppedDown: vi.fn().mockResolvedValue(undefined),
  logBenchmarkSampled: vi.fn().mockResolvedValue(undefined),
  logWeather: vi.fn().mockResolvedValue(undefined),
}));

import { logEffectsInitialized } from "../../state/clientLogger";
import { WebGL2Scene } from "./WebGL2Scene";
import { resolveVisualTests } from "./visualTests";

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

  it("restores demo fire and flag visuals when tests are empty for cty_demo", () => {
    expect(DEMO_CITY_SNAPSHOT.cityId).toBe("cty_demo");
    const visual = resolveVisualTests(DEMO_CITY_SNAPSHOT.cityId ?? "", {});
    expect(visual.b_go_main).toEqual({
      status: "fail",
      previous: "pass",
      staleSinceEdit: false,
    });
    expect(visual.b_ts_app).toEqual({
      status: "pass",
      previous: "fail",
      staleSinceEdit: false,
    });
    expect(visual.b_rs_eng).toEqual({
      status: "pass",
      previous: null,
      staleSinceEdit: false,
    });
    const go = visual.b_go_main;
    const ts = visual.b_ts_app;
    const rs = visual.b_rs_eng;
    expect(go).toBeDefined();
    expect(ts).toBeDefined();
    expect(rs).toBeDefined();
    if (go && ts && rs) {
      expect(resolveTestVisual(go.status, go.previous, go.staleSinceEdit)).toBe("fire");
      expect(resolveTestVisual(ts.status, ts.previous, ts.staleSinceEdit)).toBe("extinguish");
      expect(resolveTestVisual(rs.status, rs.previous, rs.staleSinceEdit)).toBe("craneFlag");
    }
    const incoming = {
      b_go_main: { status: "pass" as const, previous: null, staleSinceEdit: false },
    };
    expect(resolveVisualTests("cty_demo", incoming)).toBe(incoming);
    expect(resolveVisualTests("cty_other", {})).toEqual({});
  });
});
