import { WEATHERS, type WeatherKind } from "../../state/weather";
import type { TestVisual } from "../testEffects";

export type ParticleKind = "flame" | "smoke" | "steam" | "rain" | "snow";

export const PARTICLE_CAPS: Record<ParticleKind, number> = {
  flame: 64,
  smoke: 48,
  steam: 32,
  rain: 512,
  snow: 384,
};

export const REDUCED_PARTICLE_CAPS: Record<ParticleKind, number> = {
  flame: 24,
  smoke: 16,
  steam: 12,
  rain: 128,
  snow: 96,
};

export interface ParticleSpawn {
  x: number;
  y: number;
  z: number;
  life: number;
  vx?: number;
  vy?: number;
  vz?: number;
  size?: number;
}

export interface Particle {
  alive: boolean;
  x: number;
  y: number;
  z: number;
  vx: number;
  vy: number;
  vz: number;
  age: number;
  life: number;
  size: number;
}

export interface ParticlePool {
  kind: ParticleKind;
  cap: number;
  particles: Particle[];
  liveCount: number;
  spawn: (opts: ParticleSpawn) => boolean;
  step: (dt: number) => void;
}

export function particleCap(kind: ParticleKind, reducedEffects: boolean): number {
  return reducedEffects ? REDUCED_PARTICLE_CAPS[kind] : PARTICLE_CAPS[kind];
}

export function totalParticleCap(reducedEffects: boolean): number {
  return (Object.keys(PARTICLE_CAPS) as ParticleKind[]).reduce(
    (sum, kind) => sum + particleCap(kind, reducedEffects),
    0,
  );
}

function emptyParticle(): Particle {
  return {
    alive: false,
    x: 0,
    y: 0,
    z: 0,
    vx: 0,
    vy: 0,
    vz: 0,
    age: 0,
    life: 1,
    size: 1,
  };
}

export function createParticlePool(kind: ParticleKind, reducedEffects = false): ParticlePool {
  const cap = particleCap(kind, reducedEffects);
  const particles = Array.from({ length: cap }, () => emptyParticle());
  const pool: ParticlePool = {
    kind,
    cap,
    particles,
    liveCount: 0,
    spawn(opts) {
      const slot = particles.find((p) => !p.alive);
      if (!slot) return false;
      slot.alive = true;
      slot.x = opts.x;
      slot.y = opts.y;
      slot.z = opts.z;
      slot.vx = opts.vx ?? 0;
      slot.vy = opts.vy ?? defaultVy(kind);
      slot.vz = opts.vz ?? 0;
      slot.age = 0;
      slot.life = Math.max(opts.life, 0.05);
      slot.size = opts.size ?? defaultSize(kind);
      pool.liveCount += 1;
      return true;
    },
    step(dt) {
      for (const p of particles) {
        if (!p.alive) continue;
        p.age += dt;
        p.x += p.vx * dt;
        p.y += p.vy * dt;
        p.z += p.vz * dt;
        if (p.age >= p.life) {
          p.alive = false;
          pool.liveCount -= 1;
        }
      }
    },
  };
  return pool;
}

function defaultVy(kind: ParticleKind): number {
  switch (kind) {
    case "flame":
      return 1.4;
    case "smoke":
      return 0.9;
    case "steam":
      return 1.1;
    case "rain":
      return -14;
    case "snow":
      return -1.6;
  }
}

function defaultSize(kind: ParticleKind): number {
  switch (kind) {
    case "flame":
      return 0.55;
    case "smoke":
      return 0.7;
    case "steam":
      return 0.5;
    case "rain":
      return 0.18;
    case "snow":
      return 0.22;
  }
}

export function testVisualParticleKinds(visual: TestVisual): ParticleKind[] {
  switch (visual) {
    case "fire":
      return ["flame", "smoke"];
    case "extinguish":
      return ["steam"];
    case "smolder":
      return ["smoke"];
    case "craneFlag":
    case "fadedFlag":
    case "none":
      return [];
  }
}

export function isWeatherKind(value: string | null): value is WeatherKind {
  return WEATHERS.some((weather) => weather === value);
}

/** `?weather=` pins a state, for deterministic screenshots. */
export function weatherFromQuery(search: string): WeatherKind | null {
  const raw = new URLSearchParams(search.startsWith("?") ? search.slice(1) : search).get("weather");
  return isWeatherKind(raw) ? raw : null;
}

export function reducedEffectsFromQuery(search: string): boolean {
  const raw = new URLSearchParams(search.startsWith("?") ? search.slice(1) : search).get(
    "reducedEffects",
  );
  return raw === "on" || raw === "1" || raw === "true";
}
