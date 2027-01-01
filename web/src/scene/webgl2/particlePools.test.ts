import { afterEach, describe, expect, it, vi } from "vitest";
import { resetClientLogger } from "../../state/clientLogger";
import {
  PARTICLE_CAPS,
  createParticlePool,
  fillWeather,
  particleCap,
  testVisualParticleKinds,
  totalParticleCap,
  weatherFromQuery,
} from "./particlePools";

describe("particlePools", () => {
  afterEach(() => {
    resetClientLogger();
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
  });

  it("caps each pool and refuses spawns past capacity", () => {
    const pool = createParticlePool("flame");
    expect(pool.cap).toBe(PARTICLE_CAPS.flame);
    expect(pool.liveCount).toBe(0);
    for (let i = 0; i < pool.cap; i++) {
      expect(pool.spawn({ x: 0, y: 1, z: 0, life: 1 })).toBe(true);
    }
    expect(pool.liveCount).toBe(pool.cap);
    expect(pool.spawn({ x: 1, y: 1, z: 1, life: 1 })).toBe(false);
    expect(pool.liveCount).toBe(pool.cap);
  });

  it("recycles expired particles so the pool can spawn again", () => {
    const pool = createParticlePool("smoke", true);
    expect(pool.cap).toBe(particleCap("smoke", true));
    expect(pool.spawn({ x: 0, y: 2, z: 0, life: 0.2 })).toBe(true);
    pool.step(0.25);
    expect(pool.liveCount).toBe(0);
    expect(pool.spawn({ x: 0, y: 2, z: 0, life: 1 })).toBe(true);
    expect(pool.liveCount).toBe(1);
  });

  it("reads the weather pin and maps test visuals onto billboard particle kinds", () => {
    expect(testVisualParticleKinds("fire")).toEqual(["flame", "smoke"]);
    expect(testVisualParticleKinds("extinguish")).toEqual(["steam"]);
    expect(testVisualParticleKinds("smolder")).toEqual(["smoke"]);
    expect(testVisualParticleKinds("none")).toEqual([]);
    expect(totalParticleCap(false)).toBeGreaterThan(totalParticleCap(true));
    expect(weatherFromQuery("?renderer=webgl2&weather=snow")).toBe("snow");
    expect(weatherFromQuery("?renderer=webgl2")).toBeNull();
  });

  it("emits renderer.effects_initialized with particle caps and reduced_effects", async () => {
    const fetchMock = vi.fn().mockResolvedValue({ ok: true, status: 202 });
    vi.stubGlobal("fetch", fetchMock);
    vi.stubGlobal("navigator", { userAgent: "Mozilla/5.0 Chrome/120.0.0.0" });
    const { logEffectsInitialized } = await import("../../state/clientLogger");
    await logEffectsInitialized({
      renderer: "webgl2",
      particle_cap: totalParticleCap(false),
      reduced_effects: false,
      tilt_shift: true,
      contact_shadows: true,
      soft_shadows: true,
      water: true,
      particles: true,
    });
    expect(fetchMock).toHaveBeenCalledTimes(1);
    const init = fetchMock.mock.calls[0]?.[1] as RequestInit;
    const rawBody = typeof init.body === "string" ? init.body : "";
    const body = JSON.parse(rawBody) as Record<string, unknown>;
    expect(body.event).toBe("renderer.effects_initialized");
    expect(body.renderer).toBe("webgl2");
    expect(body.browser).toBe("chromium");
    expect(body.particle_cap).toBe(totalParticleCap(false));
    expect(body.reduced_effects).toBe(false);
    expect(body.tilt_shift).toBe(true);
    expect(body.particles).toBe(true);
    expect(typeof body.session_id).toBe("string");
  });

  it("staggers weather lifetimes so drops do not all respawn in one wave", () => {
    const pool = createParticlePool("rain", true);
    let seed = 0;
    const random = () => (seed = (seed + 0.37) % 1);
    fillWeather(pool, { minX: 0, maxX: 10, minZ: 0, maxZ: 10 }, 64, random);
    expect(pool.liveCount).toBe(64);
    pool.step(1.4);
    expect(pool.liveCount).toBeGreaterThan(0);
    expect(pool.liveCount).toBeLessThan(64);
  });
});
