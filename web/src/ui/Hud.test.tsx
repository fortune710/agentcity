import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { Hud } from "./Hud";

describe("Hud", () => {
  it("shows the WebGL2 badge and current quality tier", () => {
    render(
      <Hud cityName="benchmark-5000" buildingCount={5000} renderer="webgl2" qualityTier="medium" />,
    );
    expect(screen.getByLabelText("city hud")).toHaveTextContent("5000 buildings");
    expect(screen.getByText("WebGL2")).toBeInTheDocument();
    expect(screen.getByTestId("quality-badge")).toHaveTextContent("medium");
  });

  it("hides chrome in demo mode", () => {
    render(<Hud cityName="demo" buildingCount={6} renderer="webgl2" qualityTier="high" demo />);
    expect(screen.queryByLabelText("city hud")).not.toBeInTheDocument();
  });
});
