import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { App } from "./App";

describe("App", () => {
  it("renders the AgentCity brand", () => {
    render(<App />);
    expect(screen.getByRole("heading", { name: "AgentCity" })).toBeInTheDocument();
  });
});
