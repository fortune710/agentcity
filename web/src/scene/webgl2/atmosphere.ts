import type { TimeOfDay, WeatherKind } from "../../state/weather";

export interface Atmosphere {
  sky: string;
  sun: string;
  sunIntensity: number;
  ambient: number;
  skyLight: number;
  /** Shadow darkness, 0..1. Fainter shadows are also drawn softer. */
  shadow: number;
  /** Multiplies the custom facade and water shaders, which ignore scene lights. */
  tint: string;
  /** Fog amount at the far edge of the city. Status effects are never fogged. */
  fog: number;
  /** Share of the precipitation particle cap in use. */
  rain: number;
  snow: number;
}

interface Daytime {
  sky: string;
  overcastSky: string;
  sun: string;
  sunIntensity: number;
  ambient: number;
  skyLight: number;
  tint: string;
}

const TIMES: Record<TimeOfDay, Daytime> = {
  daylight: {
    sky: "#8eb6c9",
    overcastSky: "#a9b4bd",
    sun: "#ffffff",
    sunIntensity: 1.15,
    ambient: 0.4,
    skyLight: 0.35,
    tint: "#ffffff",
  },
  "golden-hour": {
    sky: "#e0a877",
    overcastSky: "#b09a91",
    sun: "#ffc892",
    sunIntensity: 1.5,
    ambient: 0.55,
    skyLight: 0.4,
    tint: "#ffe6c8",
  },
  night: {
    sky: "#2c4068",
    overcastSky: "#37404f",
    sun: "#c3d2ff",
    sunIntensity: 0.55,
    ambient: 0.55,
    skyLight: 0.45,
    tint: "#b9c6ee",
  },
};

interface Sky {
  overcast: number;
  fog: number;
  rain: number;
  snow: number;
}

const SKIES: Record<WeatherKind, Sky> = {
  clear: { overcast: 0, fog: 0, rain: 0, snow: 0 },
  cloudy: { overcast: 0.55, fog: 0.08, rain: 0, snow: 0 },
  rain: { overcast: 0.7, fog: 0.15, rain: 0.6, snow: 0 },
  fog: { overcast: 0.7, fog: 0.5, rain: 0, snow: 0 },
  snow: { overcast: 0.45, fog: 0.22, rain: 0, snow: 1 },
  storm: { overcast: 0.95, fog: 0.25, rain: 1, snow: 0 },
};

const lerp = (a: number, b: number, t: number) => a * (1 - t) + b * t;

function mixHex(a: string, b: string, t: number): string {
  const from = Number.parseInt(a.slice(1), 16);
  const to = Number.parseInt(b.slice(1), 16);
  const channel = (shift: number) =>
    Math.round(lerp((from >> shift) & 0xff, (to >> shift) & 0xff, t))
      .toString(16)
      .padStart(2, "0");
  return `#${channel(16)}${channel(8)}${channel(0)}`;
}

export function atmosphereFor(weather: WeatherKind, time: TimeOfDay): Atmosphere {
  const day = TIMES[time];
  const { overcast, fog, rain, snow } = SKIES[weather];
  return {
    sky: mixHex(day.sky, day.overcastSky, overcast),
    sun: day.sun,
    sunIntensity: day.sunIntensity * (1 - 0.65 * overcast),
    ambient: day.ambient * (1 - 0.15 * overcast),
    skyLight: day.skyLight,
    shadow: 1 - 0.7 * overcast,
    tint: mixHex(day.tint, "#000000", 0.18 * overcast),
    fog,
    rain,
    snow,
  };
}

export function mixAtmosphere(a: Atmosphere, b: Atmosphere, t: number): Atmosphere {
  return {
    sky: mixHex(a.sky, b.sky, t),
    sun: mixHex(a.sun, b.sun, t),
    sunIntensity: lerp(a.sunIntensity, b.sunIntensity, t),
    ambient: lerp(a.ambient, b.ambient, t),
    skyLight: lerp(a.skyLight, b.skyLight, t),
    shadow: lerp(a.shadow, b.shadow, t),
    tint: mixHex(a.tint, b.tint, t),
    fog: lerp(a.fog, b.fog, t),
    rain: lerp(a.rain, b.rain, t),
    snow: lerp(a.snow, b.snow, t),
  };
}

export const FADE_SECONDS = 8;

export function createCrossfade(initial: Atmosphere) {
  let from = initial;
  let to = initial;
  let current = initial;
  let elapsed = FADE_SECONDS;
  return {
    retarget(next: Atmosphere): void {
      from = current;
      to = next;
      elapsed = 0;
    },
    step(seconds: number): Atmosphere {
      elapsed = Math.min(FADE_SECONDS, elapsed + seconds);
      current = mixAtmosphere(from, to, elapsed / FADE_SECONDS);
      return current;
    },
  };
}

/**
 * Linear fog (smoothstep between near and far) that is clear at the front of the
 * city and reaches exactly `amount` at its far edge.
 */
export function fogRange(
  amount: number,
  distance: number,
  span: number,
): { near: number; far: number } {
  const near = distance - span / 2;
  if (amount <= 0) return { near, far: near + span * 1e6 };
  const edge = 0.5 - Math.sin(Math.asin(1 - 2 * amount) / 3);
  return { near, far: near + span / edge };
}
