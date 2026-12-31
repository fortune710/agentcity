import { render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { DEMO_CITY_SNAPSHOT } from "./webgl2/sceneModel";

vi.mock("./webgl2/WebGL2Scene", () => ({
  WebGL2Scene: () => <div data-testid="webgl2-scene">webgl2 city</div>,
}));

vi.mock("./WebGPUCanvas", () => ({
  WebGPUCanvas: ({ children }: { children?: React.ReactNode }) => (
    <div data-testid="webgpu-canvas">{children}</div>
  ),
}));

import { CityCanvas } from "./CityCanvas";

describe("CityCanvas", () => {
  it("mounts the WebGL 2.0 scene when the backend is webgl2", () => {
    render(<CityCanvas renderer="webgl2" snapshot={DEMO_CITY_SNAPSHOT} />);
    expect(screen.getByTestId("webgl2-scene")).toBeInTheDocument();
    expect(screen.queryByTestId("webgpu-canvas")).not.toBeInTheDocument();
  });

  it("mounts the WebGPU canvas when the backend is webgpu", () => {
    render(<CityCanvas renderer="webgpu" snapshot={DEMO_CITY_SNAPSHOT} />);
    expect(screen.getByTestId("webgpu-canvas")).toBeInTheDocument();
    expect(screen.queryByTestId("webgl2-scene")).not.toBeInTheDocument();
  });
});
