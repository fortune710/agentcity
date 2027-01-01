import { describe, expect, it } from "vitest";
import { TIMES_OF_DAY, WEATHERS } from "../../state/weather";
import {
  atmosphereFor,
  createCrossfade,
  FADE_SECONDS,
  fogRange,
  mixAtmosphere,
} from "./atmosphere";

const luminance = (hex: string) => {
  const value = Number.parseInt(hex.slice(1), 16);
  return 0.3 * (value >> 16) + 0.6 * ((value >> 8) & 0xff) + 0.1 * (value & 0xff);
};

/** three.js fog is a smoothstep between near and far. */
const fogAt = (depth: number, { near, far }: { near: number; far: number }) => {
  const t = Math.min(1, Math.max(0, (depth - near) / (far - near)));
  return t * t * (3 - 2 * t);
};

describe("atmosphere presets", () => {
  it("keeps the original lighting for a clear day", () => {
    expect(atmosphereFor("clear", "daylight")).toMatchObject({
      sky: "#8eb6c9",
      sunIntensity: 1.15,
      ambient: 0.4,
      skyLight: 0.35,
      tint: "#ffffff",
      fog: 0,
      rain: 0,
      snow: 0,
    });
  });

  it("darkens toward night and warms at golden hour", () => {
    const day = atmosphereFor("clear", "daylight");
    const golden = atmosphereFor("clear", "golden-hour");
    const night = atmosphereFor("clear", "night");
    expect(luminance(night.sky)).toBeLessThan(luminance(day.sky) / 2);
    expect(night.sunIntensity).toBeLessThan(day.sunIntensity / 2);
    const warmth = (hex: string) =>
      Number.parseInt(hex.slice(1, 3), 16) - Number.parseInt(hex.slice(5, 7), 16);
    expect(warmth(golden.sun)).toBeGreaterThan(warmth(day.sun));
    expect(warmth(golden.tint)).toBeGreaterThan(warmth(day.tint));
  });

  it("rains in rain and storm, snows in snow, and dims the sun under cloud", () => {
    const of = (weather: (typeof WEATHERS)[number]) => atmosphereFor(weather, "daylight");
    expect(of("rain").rain).toBeGreaterThan(0);
    expect(of("storm").rain).toBeGreaterThan(of("rain").rain);
    expect(of("snow").snow).toBeGreaterThan(0);
    expect(of("cloudy").rain + of("cloudy").snow + of("fog").rain).toBe(0);
    expect(of("cloudy").sunIntensity).toBeLessThan(of("clear").sunIntensity);
    expect(of("cloudy").shadow).toBeLessThan(of("clear").shadow);
    expect(of("fog").fog).toBeGreaterThan(of("cloudy").fog);
  });

  it("never lets fog or darkness hide the city", () => {
    for (const weather of WEATHERS) {
      for (const time of TIMES_OF_DAY) {
        const look = atmosphereFor(weather, time);
        expect(look.fog).toBeLessThanOrEqual(0.5);
        expect(look.ambient).toBeGreaterThanOrEqual(0.2);
        expect(luminance(look.tint)).toBeGreaterThan(90);
      }
    }
  });

  it("limits fog at the far edge of the city to the preset amount", () => {
    const distance = 200;
    const span = 60;
    const range = fogRange(0.45, distance, span);
    expect(fogAt(distance - span / 2, range)).toBe(0);
    expect(fogAt(distance + span / 2, range)).toBeGreaterThan(0.2);
    expect(fogAt(distance + span / 2, range)).toBeCloseTo(0.45);
    expect(fogAt(distance + span / 2, fogRange(0, distance, span))).toBeCloseTo(0);
  });

  it("cross-fades to a new target, starting from wherever it is", () => {
    const day = atmosphereFor("clear", "daylight");
    const night = atmosphereFor("clear", "night");
    const fade = createCrossfade(day);
    expect(fade.step(1)).toEqual(day);
    fade.retarget(night);
    const half = fade.step(FADE_SECONDS / 2);
    expect(half.sunIntensity).toBeCloseTo((day.sunIntensity + night.sunIntensity) / 2);
    fade.retarget(day);
    expect(fade.step(0)).toEqual(half);
    expect(fade.step(FADE_SECONDS * 3)).toEqual(day);
  });

  it("blends every value between two presets", () => {
    const day = atmosphereFor("clear", "daylight");
    const storm = atmosphereFor("storm", "night");
    expect(mixAtmosphere(day, storm, 0)).toEqual(day);
    expect(mixAtmosphere(day, storm, 1)).toEqual(storm);
    const half = mixAtmosphere(day, storm, 0.5);
    expect(half.sunIntensity).toBeCloseTo((day.sunIntensity + storm.sunIntensity) / 2);
    expect(half.rain).toBeCloseTo(storm.rain / 2);
    expect(luminance(half.sky)).toBeLessThan(luminance(day.sky));
    expect(luminance(half.sky)).toBeGreaterThan(luminance(storm.sky));
  });
});
