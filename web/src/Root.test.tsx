import { render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { Root } from "./Root";

vi.mock("./App", () => ({ App: () => <p>the local app</p> }));
vi.mock("./pages/CityPage", () => ({
  CityPage: ({ cityId }: { cityId: string }) => <p>city {cityId}</p>,
}));

const id = "cty_0123456789abcdef01234567";

afterEach(() => {
  vi.unstubAllGlobals();
});

describe("Root", () => {
  it.each([`/c/${id}`, `/c/${id}/`])("shows the city at %s", (pathname) => {
    render(<Root pathname={pathname} hosted />);
    expect(screen.getByText(`city ${id}`)).toBeInTheDocument();
  });

  it("is the local app on the user's own machine", () => {
    render(<Root pathname="/" hosted={false} />);
    expect(screen.getByText("the local app")).toBeInTheDocument();
  });

  // The hosted site has no local server for the app to connect to.
  it.each(["/", "/c/", "/c/cty_123", "/anything"])(
    "says there is no city at %s on the hosted site",
    (pathname) => {
      const socket = vi.fn();
      vi.stubGlobal("WebSocket", socket);
      render(<Root pathname={pathname} hosted />);
      expect(screen.getByRole("heading")).toHaveTextContent("AgentCity");
      expect(screen.queryByText("the local app")).not.toBeInTheDocument();
      expect(socket).not.toHaveBeenCalled();
    },
  );
});
