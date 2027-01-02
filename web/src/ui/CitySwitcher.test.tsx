import { fireEvent, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { renderWithQuery } from "../test/renderWithQuery";
import { LiveCitySwitcher } from "./CitySwitcher";

const two = [
  { id: "c_a", name: "alpha", path: "/code/a", live: true },
  { id: "c_b", name: "beta", path: "/code/b", live: true },
];

function serveCities(body: unknown, ok = true) {
  const fetch = vi.fn(() => Promise.resolve({ ok, json: () => Promise.resolve(body) }));
  vi.stubGlobal("fetch", fetch);
  return fetch;
}

afterEach(() => {
  vi.unstubAllGlobals();
});

describe("LiveCitySwitcher", () => {
  it("selects the city in the address and opens another one", async () => {
    serveCities(two);
    const navigate = vi.fn();
    renderWithQuery(<LiveCitySwitcher search="?renderer=webgl2&city=c_b" navigate={navigate} />);

    const select = await screen.findByRole("combobox");
    expect(select).toHaveValue("c_b");
    fireEvent.change(select, { target: { value: "c_a" } });
    expect(navigate).toHaveBeenCalledWith("?renderer=webgl2&city=c_a");
  });

  it("selects the first city when the address names none", async () => {
    serveCities(two);
    renderWithQuery(<LiveCitySwitcher search="" navigate={vi.fn()} />);
    expect(await screen.findByRole("combobox")).toHaveValue("c_a");
  });

  it.each([
    ["cities that cannot be switched to", two.map(({ live: _, ...city }) => city), true],
    ["an error reply", two, false],
    ["something else than a list", { cities: two }, true],
  ])("shows nothing for %s", async (_, body, ok) => {
    const fetch = serveCities(body, ok);
    const { container } = renderWithQuery(<LiveCitySwitcher search="" navigate={vi.fn()} />);
    await waitFor(() => {
      expect(fetch).toHaveBeenCalledWith("/api/cities", expect.anything());
    });
    await Promise.resolve();
    expect(container).toBeEmptyDOMElement();
  });

  it("shows nothing when the server cannot be reached", async () => {
    const fetch = vi.fn(() => Promise.reject(new TypeError("offline")));
    vi.stubGlobal("fetch", fetch);
    const { container } = renderWithQuery(<LiveCitySwitcher search="" navigate={vi.fn()} />);
    await waitFor(() => {
      expect(fetch).toHaveBeenCalled();
    });
    expect(container).toBeEmptyDOMElement();
  });
});
