import { render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";

vi.mock("./scene/WebGPUCanvas", () => ({
  WebGPUCanvas: ({ children }: { children?: React.ReactNode }) => (
    <div data-testid="webgpu-canvas">{children}</div>
  ),
}));

import { App } from "./App";

describe("App", () => {
  it("renders the AgentCity brand", () => {
    render(<App />);
    expect(screen.getByRole("heading", { name: "AgentCity" })).toBeInTheDocument();
  });
});
