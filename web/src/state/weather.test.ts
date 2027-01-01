import { act, renderHook } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { pickWeather, rotationDelay, useWeather, WEATHERS, type WeatherSetting } from "./weather";

const MINUTE = 60_000;

describe("random weather", () => {
  it("can reach every state and never repeats the previous one", () => {
    const seen = new Set(
      Array.from({ length: 60 }, (_, i) => pickWeather(null, () => (i % 6) / 6)),
    );
    expect(seen).toEqual(new Set(WEATHERS));
    for (const previous of WEATHERS) {
      for (const roll of [0, 0.25, 0.5, 0.75, 0.999]) {
        expect(pickWeather(previous, () => roll)).not.toBe(previous);
      }
    }
  });

  it("waits 10 to 20 minutes between changes", () => {
    expect(rotationDelay(() => 0)).toBe(10 * MINUTE);
    expect(rotationDelay(() => 0.5)).toBe(15 * MINUTE);
    expect(rotationDelay(() => 1)).toBe(20 * MINUTE);
  });
});

describe("useWeather", () => {
  beforeEach(() => {
    vi.useFakeTimers();
    vi.spyOn(Math, "random").mockReturnValue(0);
  });
  afterEach(() => {
    vi.useRealTimers();
    vi.restoreAllMocks();
  });

  const advance = (ms: number) => {
    act(() => {
      vi.advanceTimersByTime(ms);
    });
  };

  it("rotates on its timer when set to random", () => {
    const onChange = vi.fn();
    const { result } = renderHook(() => useWeather("random", onChange));
    const first = result.current;
    expect(onChange).toHaveBeenLastCalledWith(first, "random", 10 * MINUTE);
    advance(10 * MINUTE - 1);
    expect(result.current).toBe(first);
    advance(1);
    expect(result.current).not.toBe(first);
    advance(10 * MINUTE);
    expect(onChange).toHaveBeenCalledTimes(3);
  });

  it("holds a pinned state and resumes rotating when unpinned", () => {
    const onChange = vi.fn();
    const { result, rerender } = renderHook(
      ({ setting }: { setting: WeatherSetting }) => useWeather(setting, onChange),
      { initialProps: { setting: "snow" as WeatherSetting } },
    );
    advance(60 * MINUTE);
    expect(result.current).toBe("snow");
    expect(onChange).toHaveBeenCalledTimes(1);
    expect(onChange).toHaveBeenLastCalledWith("snow", "pinned", null);
    rerender({ setting: "random" });
    expect(result.current).not.toBe("snow");
    rerender({ setting: "fog" });
    advance(60 * MINUTE);
    expect(result.current).toBe("fog");
  });

  it("neither reports nor rotates until settings have loaded", () => {
    const onChange = vi.fn();
    const { rerender } = renderHook(
      ({ ready }: { ready: boolean }) => useWeather("random", onChange, ready),
      { initialProps: { ready: false } },
    );
    advance(60 * MINUTE);
    expect(onChange).not.toHaveBeenCalled();
    rerender({ ready: true });
    expect(onChange).toHaveBeenCalledTimes(1);
  });
});
