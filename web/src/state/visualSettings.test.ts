import { act, renderHook, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import {
  DEFAULT_SETTINGS,
  effectsFor,
  parseSettings,
  STORAGE_KEY,
  useVisualSettings,
} from "./visualSettings";
import { queryWrapper } from "../test/renderWithQuery";

const serverPrefs = (body: unknown) => {
  vi.stubGlobal(
    "fetch",
    vi.fn().mockResolvedValue({ ok: true, json: () => Promise.resolve(body) }),
  );
};

describe("parseSettings", () => {
  it("keeps known values and drops the rest", () => {
    expect(
      parseSettings({ weather: "fog", timeOfDay: "noon", reducedEffects: "1", theme: "voxel" }),
    ).toEqual({ weather: "fog", reducedEffects: "on" });
    expect(parseSettings({ weather: "random", reducedEffects: "off" })).toEqual({
      weather: "random",
      reducedEffects: "off",
    });
    expect(parseSettings(null)).toEqual({});
    expect(parseSettings("snow")).toEqual({});
  });
});

describe("effectsFor", () => {
  it("drops precipitation only when reduced effects is explicitly on", () => {
    expect(effectsFor("auto", "high")).toEqual({ reducedEffects: false, precipitation: true });
    expect(effectsFor("auto", "low")).toEqual({ reducedEffects: true, precipitation: true });
    expect(effectsFor("on", "high")).toEqual({ reducedEffects: true, precipitation: false });
    expect(effectsFor("off", "low")).toEqual({ reducedEffects: false, precipitation: true });
  });
});

describe("useVisualSettings", () => {
  beforeEach(() => {
    window.localStorage.clear();
    serverPrefs({ weather: "random", timeOfDay: "daylight", reducedEffects: "auto" });
  });
  afterEach(() => {
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
  });

  const load = async (search = "") => {
    const hook = renderHook(() => useVisualSettings(search), { wrapper: queryWrapper() });
    await waitFor(() => {
      expect(hook.result.current.ready).toBe(true);
    });
    return hook;
  };

  it("defaults to random weather in daylight", async () => {
    const { result } = await load();
    expect(result.current.settings).toEqual(DEFAULT_SETTINGS);
    expect(DEFAULT_SETTINGS.weather).toBe("random");
  });

  it("layers server defaults, saved choices and the URL", async () => {
    serverPrefs({ weather: "rain", timeOfDay: "night", reducedEffects: "on" });
    window.localStorage.setItem(STORAGE_KEY, JSON.stringify({ timeOfDay: "golden-hour" }));
    const { result } = await load("?reducedEffects=off");
    expect(result.current.settings).toEqual({
      weather: "rain",
      timeOfDay: "golden-hour",
      reducedEffects: "off",
    });
  });

  it("applies a choice over the URL and saves only what the user picked", async () => {
    serverPrefs({ weather: "rain", timeOfDay: "night" });
    const { result } = await load("?weather=snow");
    act(() => {
      result.current.update({ weather: "fog" });
    });
    expect(result.current.settings.weather).toBe("fog");
    expect(result.current.settings.timeOfDay).toBe("night");
    expect(JSON.parse(window.localStorage.getItem(STORAGE_KEY) ?? "")).toEqual({ weather: "fog" });
  });

  it("still works with no server, broken storage contents or blocked storage", async () => {
    vi.stubGlobal("fetch", vi.fn().mockRejectedValue(new Error("offline")));
    window.localStorage.setItem(STORAGE_KEY, "{not json");
    const { result } = await load();
    expect(result.current.settings).toEqual(DEFAULT_SETTINGS);
    vi.spyOn(Storage.prototype, "setItem").mockImplementation(() => {
      throw new Error("blocked");
    });
    act(() => {
      result.current.update({ timeOfDay: "night" });
    });
    expect(result.current.settings.timeOfDay).toBe("night");
  });
});
