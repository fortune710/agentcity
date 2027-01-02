import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { VerificationBadge } from "./VerificationBadge";

describe("VerificationBadge", () => {
  it("says that the counts are self-reported, and what that means", () => {
    render(<VerificationBadge verification="self_reported" />);
    const badge = screen.getByTestId("verification-badge");
    expect(badge).toHaveTextContent("Self-Reported");
    const tooltip = screen.getByRole("tooltip", { hidden: true });
    expect(tooltip).toHaveTextContent(/not been checked against the repository/);
    expect(badge).toHaveAttribute("aria-describedby", tooltip.id);
    // Reachable by keyboard, so that the tooltip is too.
    expect(badge).toHaveAttribute("tabindex", "0");
  });

  it("claims nothing when the server says something else", () => {
    const { container } = render(<VerificationBadge verification={undefined} />);
    expect(container).toBeEmptyDOMElement();
  });
});
