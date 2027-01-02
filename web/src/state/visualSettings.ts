import { useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { preferencesQuery } from "../queries/localServer";
import { logSettingsChanged } from "./clientLogger";
import { TIMES_OF_DAY, WEATHERS, type TimeOfDay, type WeatherSetting } from "./weather";

export const WEATHER_SETTINGS = ["random", ...WEATHERS] as const;
export const REDUCED_EFFECTS = ["auto", "on", "off"] as const;
export type ReducedEffects = (typeof REDUCED_EFFECTS)[number];

export interface VisualSettings {
  weather: WeatherSetting;
  timeOfDay: TimeOfDay;
  reducedEffects: ReducedEffects;
}

export const DEFAULT_SETTINGS: VisualSettings = {
  weather: "random",
  timeOfDay: "daylight",
  reducedEffects: "auto",
};

export const STORAGE_KEY = "agentcity.visualSettings";

/** Keeps only known values, whether they came from the URL, storage or the server. */
export function parseSettings(source: unknown): Partial<VisualSettings> {
  if (!source || typeof source !== "object") return {};
  const raw = source as Record<string, unknown>;
  const found: Partial<VisualSettings> = {};
  const weather = WEATHER_SETTINGS.find((value) => value === raw.weather);
  const timeOfDay = TIMES_OF_DAY.find((value) => value === raw.timeOfDay);
  const effects = raw.reducedEffects === "1" || raw.reducedEffects === "true" ? "on" : undefined;
  const reducedEffects = effects ?? REDUCED_EFFECTS.find((value) => value === raw.reducedEffects);
  if (weather) found.weather = weather;
  if (timeOfDay) found.timeOfDay = timeOfDay;
  if (reducedEffects) found.reducedEffects = reducedEffects;
  return found;
}

/** "auto" follows the quality tier; only an explicit "on" also stops rain and snow. */
export function effectsFor(
  setting: ReducedEffects,
  tier: string,
): { reducedEffects: boolean; precipitation: boolean } {
  return {
    reducedEffects: setting === "on" || (setting === "auto" && tier === "low"),
    precipitation: setting !== "on",
  };
}

function readSaved(): Partial<VisualSettings> {
  try {
    return parseSettings(JSON.parse(window.localStorage.getItem(STORAGE_KEY) ?? "null"));
  } catch {
    return {};
  }
}

function save(settings: Partial<VisualSettings>): void {
  try {
    window.localStorage.setItem(STORAGE_KEY, JSON.stringify(settings));
  } catch {
    // Storage can be blocked; the choice then lasts until the page closes.
  }
}

/**
 * Local, cosmetic settings. Later layers win: built-in defaults, config file,
 * saved choices, URL query, then anything picked since the page loaded.
 */
export function useVisualSettings(search: string) {
  const server = useQuery(preferencesQuery);
  const [saved, setSaved] = useState(readSaved);
  const [picked, setPicked] = useState<Partial<VisualSettings>>({});

  const settings: VisualSettings = {
    ...DEFAULT_SETTINGS,
    ...parseSettings(server.data),
    ...saved,
    ...parseSettings(Object.fromEntries(new URLSearchParams(search))),
    ...picked,
  };

  const update = (change: Partial<VisualSettings>): void => {
    const next = { ...saved, ...change };
    setSaved(next);
    setPicked((current) => ({ ...current, ...change }));
    save(next);
    void logSettingsChanged({ ...change });
  };

  return { settings, ready: !server.isPending, update };
}
