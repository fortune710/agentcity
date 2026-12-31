import { render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { DiffDrawer } from "./DiffDrawer";

describe("DiffDrawer", () => {
  it("renders unified diff hunks for git repos", () => {
    render(
      <DiffDrawer
        open
        buildingId="b_1"
        path="internal/a.go"
        mode="git"
        hunks={[{ header: "@@ -1 +1 @@", lines: ["-old", "+new"] }]}
        onClose={vi.fn()}
      />,
    );
    expect(screen.getByText(/unified diff/)).toBeInTheDocument();
    expect(screen.getByText(/@@ -1 \+1 @@/)).toBeInTheDocument();
  });

  it("renders file preview for non-git folders", () => {
    render(
      <DiffDrawer
        open
        buildingId="b_2"
        path="readme.md"
        mode="preview"
        preview="# Hello"
        onClose={vi.fn()}
      />,
    );
    expect(screen.getByText(/file preview/)).toBeInTheDocument();
    expect(screen.getByText("# Hello")).toBeInTheDocument();
  });
});
