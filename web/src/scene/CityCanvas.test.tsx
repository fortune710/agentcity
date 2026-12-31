import { render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { DEMO_CITY_SNAPSHOT } from "./webgl2/sceneModel";

vi.mock("./webgl2/WebGL2Scene", () => ({
  WebGL2Scene: () => <div data-testid="webgl2-scene">metropolis city</div>,
}));

import { CityCanvas } from "./CityCanvas";

describe("CityCanvas", () => {
  it("mounts the shared Metropolis scene for WebGL 2.0", () => {
    render(<CityCanvas renderer="webgl2" snapshot={DEMO_CITY_SNAPSHOT} />);
    expect(screen.getByTestId("webgl2-scene")).toBeInTheDocument();
  });

  it("mounts the shared Metropolis scene for WebGPU (kit parity)", () => {
    render(<CityCanvas renderer="webgpu" snapshot={DEMO_CITY_SNAPSHOT} />);
    expect(screen.getByTestId("webgl2-scene")).toBeInTheDocument();
  });
});
