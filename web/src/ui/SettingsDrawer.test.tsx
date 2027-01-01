import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { DEFAULT_SETTINGS } from "../state/visualSettings";
import { SettingsDrawer } from "./SettingsDrawer";

describe("SettingsDrawer", () => {
  it("is closed until asked for, then reports each choice", () => {
    const onChange = vi.fn();
    render(<SettingsDrawer settings={DEFAULT_SETTINGS} onChange={onChange} />);
    expect(screen.queryByLabelText("Weather")).toBeNull();

    fireEvent.click(screen.getByRole("button", { name: "Settings" }));
    expect(screen.getByLabelText("Weather")).toHaveValue("random");
    expect(screen.getByLabelText("Time of day")).toHaveValue("daylight");
    expect(screen.getByLabelText("Reduced effects")).toHaveValue("auto");

    fireEvent.change(screen.getByLabelText("Weather"), { target: { value: "snow" } });
    fireEvent.change(screen.getByLabelText("Time of day"), { target: { value: "night" } });
    fireEvent.change(screen.getByLabelText("Reduced effects"), { target: { value: "on" } });
    expect(onChange.mock.calls).toEqual([
      [{ weather: "snow" }],
      [{ timeOfDay: "night" }],
      [{ reducedEffects: "on" }],
    ]);
  });

  it("closes on Escape and on the button", () => {
    render(<SettingsDrawer settings={DEFAULT_SETTINGS} onChange={() => undefined} />);
    const button = screen.getByRole("button", { name: "Settings" });
    fireEvent.click(button);
    expect(button).toHaveAttribute("aria-expanded", "true");
    fireEvent.keyDown(screen.getByLabelText("Weather"), { key: "Escape" });
    expect(screen.queryByLabelText("Weather")).toBeNull();
    fireEvent.click(button);
    fireEvent.click(button);
    expect(screen.queryByLabelText("Weather")).toBeNull();
  });
});
