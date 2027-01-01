import { useEffect, useRef, useState } from "react";

export const WEATHERS = ["clear", "cloudy", "rain", "fog", "snow", "storm"] as const;
export type WeatherKind = (typeof WEATHERS)[number];
export type WeatherSetting = WeatherKind | "random";

export const TIMES_OF_DAY = ["daylight", "golden-hour", "night"] as const;
export type TimeOfDay = (typeof TIMES_OF_DAY)[number];

export type WeatherChange = (
  weather: WeatherKind,
  mode: "random" | "pinned",
  nextChangeMs: number | null,
) => void;

const MIN_ROTATION_MS = 10 * 60_000;
const MAX_ROTATION_MS = 20 * 60_000;

export function pickWeather(previous: WeatherKind | null, random: () => number): WeatherKind {
  const choices = WEATHERS.filter((weather) => weather !== previous);
  const index = Math.min(Math.floor(random() * choices.length), choices.length - 1);
  return choices[index] ?? "clear";
}

export function rotationDelay(random: () => number): number {
  return Math.round(MIN_ROTATION_MS + random() * (MAX_ROTATION_MS - MIN_ROTATION_MS));
}

export function timeOfDayFromQuery(search: string): TimeOfDay | null {
  const value = new URLSearchParams(search).get("timeOfDay");
  return TIMES_OF_DAY.find((time) => time === value) ?? null;
}

/** The weather to draw: the pinned state, or one that rotates on a local timer. */
export function useWeather(setting: WeatherSetting, onChange?: WeatherChange): WeatherKind {
  const [rolled, setRolled] = useState<WeatherKind>(() => pickWeather(null, Math.random));
  const report = useRef(onChange);
  useEffect(() => {
    report.current = onChange;
  }, [onChange]);

  useEffect(() => {
    if (setting !== "random") {
      report.current?.(setting, "pinned", null);
      return;
    }
    const delay = rotationDelay(Math.random);
    report.current?.(rolled, "random", delay);
    const timer = setTimeout(() => {
      setRolled(pickWeather(rolled, Math.random));
    }, delay);
    return () => {
      clearTimeout(timer);
    };
  }, [setting, rolled]);

  return setting === "random" ? rolled : setting;
}
