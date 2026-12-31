import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { RendererBadge } from "./RendererBadge";

describe("RendererBadge", () => {
  it("shows WebGPU when the WebGPU backend is selected", () => {
    render(<RendererBadge renderer="webgpu" />);
    expect(screen.getByText("WebGPU")).toBeInTheDocument();
    expect(screen.queryByText("WebGL2")).not.toBeInTheDocument();
  });

  it("shows WebGL2 when the WebGL 2.0 backend is selected", () => {
    render(<RendererBadge renderer="webgl2" />);
    expect(screen.getByText("WebGL2")).toBeInTheDocument();
    expect(screen.queryByText("WebGPU")).not.toBeInTheDocument();
  });
});
