import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { DemoMode } from "./DemoMode";
import { isDemoQuery } from "./demoQuery";

describe("DemoMode", () => {
  it("detects demo query flag", () => {
    expect(isDemoQuery("?demo=1")).toBe(true);
    expect(isDemoQuery("?demo=true")).toBe(true);
    expect(isDemoQuery("")).toBe(false);
  });

  it("renders recording marker when enabled", () => {
    render(<DemoMode enabled />);
    expect(screen.getByTestId("demo-mode")).toBeInTheDocument();
  });

  it("hides when disabled", () => {
    const { container } = render(<DemoMode enabled={false} />);
    expect(container.querySelector("[data-testid=demo-mode]")).toBeNull();
  });
});
