import { logger } from "../lib/logger";
import type { CrewEvent } from "./crewController";
import type { VisualSettings } from "./visualSettings";
import type { TimeOfDay, WeatherKind } from "./weather";

export interface SceneInitializedFields {
  renderer: "webgpu" | "webgl2";
  city_id: string;
  building_count: number;
  duration_ms: number;
}

export interface EffectsInitializedFields {
  renderer: "webgl2";
  particle_cap: number;
  reduced_effects: boolean;
  tilt_shift: boolean;
  contact_shadows: boolean;
  soft_shadows: boolean;
  water: boolean;
  particles: boolean;
}

export interface ShaderErrorFields {
  renderer: "webgl2";
  shader: string;
  message: string;
}

export interface RendererSelectionFields {
  renderer: "webgpu" | "webgl2";
  reason: string;
  duration_ms: number;
}

export interface QualitySteppedDownFields {
  renderer: "webgpu" | "webgl2";
  city_id: string;
  fps_avg: number;
  draw_calls: number;
  shadow_map_size: number;
  quality_tier: string;
}

export interface BenchmarkSampledFields {
  renderer: "webgpu" | "webgl2";
  city_id: string;
  fps_avg: number;
  draw_calls: number;
  shadow_map_size: number;
  quality_tier: string;
  duration_ms: number;
}

let sessionId: string | null = null;

export function resetClientLogger(): void {
  sessionId = null;
}

export function detectBrowser(ua: string): string {
  const value = ua.toLowerCase();
  if (value.includes("firefox/")) return "firefox";
  if (value.includes("edg/")) return "edge";
  if (value.includes("chrome/") || value.includes("chromium/")) return "chromium";
  if (value.includes("safari/")) return "safari";
  return "unknown";
}

export function getSessionId(): string {
  if (sessionId) return sessionId;
  const key = "agentcity.session_id";
  try {
    const existing = sessionStorage.getItem(key);
    if (existing) {
      sessionId = existing;
      return existing;
    }
    const created = crypto.randomUUID();
    sessionStorage.setItem(key, created);
    sessionId = created;
    return created;
  } catch {
    sessionId = `sess_${String(Date.now())}`;
    return sessionId;
  }
}

export async function postClientLog(payload: Record<string, unknown>): Promise<void> {
  try {
    await fetch("/api/client-logs", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(payload),
    });
  } catch (err) {
    logger.warn("client_log_post_failed", {
      event: payload.event,
      error: err instanceof Error ? err.message : "unknown",
    });
  }
}

function browserId(): string {
  return detectBrowser(typeof navigator === "undefined" ? "" : navigator.userAgent);
}

export async function logSceneInitialized(fields: SceneInitializedFields): Promise<void> {
  const payload = {
    event: "renderer.scene_initialized",
    renderer: fields.renderer,
    browser: browserId(),
    session_id: getSessionId(),
    city_id: fields.city_id,
    building_count: fields.building_count,
    duration_ms: fields.duration_ms,
  };
  logger.info("renderer.scene_initialized", payload);
  await postClientLog(payload);
}

function rendererSelectionPayload(
  event: "renderer.selected" | "renderer.fallback_triggered",
  fields: RendererSelectionFields,
): Record<string, unknown> {
  return {
    event,
    renderer: fields.renderer,
    browser: browserId(),
    reason: fields.reason,
    session_id: getSessionId(),
    duration_ms: fields.duration_ms,
  };
}

export async function logRendererSelected(fields: RendererSelectionFields): Promise<void> {
  const payload = rendererSelectionPayload("renderer.selected", fields);
  logger.info("renderer.selected", payload);
  await postClientLog(payload);
}

export async function logRendererFallbackTriggered(fields: RendererSelectionFields): Promise<void> {
  const payload = rendererSelectionPayload("renderer.fallback_triggered", fields);
  logger.warn("renderer.fallback_triggered", payload);
  await postClientLog(payload);
}

export async function logEffectsInitialized(fields: EffectsInitializedFields): Promise<void> {
  const payload = {
    event: "renderer.effects_initialized",
    renderer: fields.renderer,
    browser: browserId(),
    session_id: getSessionId(),
    particle_cap: fields.particle_cap,
    reduced_effects: fields.reduced_effects,
    tilt_shift: fields.tilt_shift,
    contact_shadows: fields.contact_shadows,
    soft_shadows: fields.soft_shadows,
    water: fields.water,
    particles: fields.particles,
  };
  logger.info("renderer.effects_initialized", payload);
  await postClientLog(payload);
}

export async function logShaderError(fields: ShaderErrorFields): Promise<void> {
  const payload = {
    event: "renderer.shader_error",
    renderer: fields.renderer,
    browser: browserId(),
    session_id: getSessionId(),
    shader: fields.shader,
    message: fields.message,
  };
  logger.error("renderer.shader_error", payload);
  await postClientLog(payload);
}

export async function logQualitySteppedDown(fields: QualitySteppedDownFields): Promise<void> {
  const payload = {
    event: "renderer.quality_stepped_down",
    renderer: fields.renderer,
    browser: browserId(),
    session_id: getSessionId(),
    city_id: fields.city_id,
    fps_avg: fields.fps_avg,
    draw_calls: fields.draw_calls,
    shadow_map_size: fields.shadow_map_size,
    quality_tier: fields.quality_tier,
  };
  logger.info("renderer.quality_stepped_down", payload);
  await postClientLog(payload);
}

export async function logBenchmarkSampled(fields: BenchmarkSampledFields): Promise<void> {
  const payload = {
    event: "renderer.benchmark_sampled",
    renderer: fields.renderer,
    browser: browserId(),
    session_id: getSessionId(),
    city_id: fields.city_id,
    fps_avg: fields.fps_avg,
    draw_calls: fields.draw_calls,
    shadow_map_size: fields.shadow_map_size,
    quality_tier: fields.quality_tier,
    duration_ms: fields.duration_ms,
  };
  logger.info("renderer.benchmark_sampled", payload);
  await postClientLog(payload);
}

export interface AnimQueueFields {
  renderer: "webgpu" | "webgl2";
  city_id: string;
  building_id: string;
  queue_depth: number;
  snapshot_seq: number;
  duration_ms: number;
}

export async function logAnimQueue(
  event: "anim_queue.coalesced" | "anim_queue.reconciled",
  fields: AnimQueueFields,
): Promise<void> {
  const payload = { event, browser: browserId(), session_id: getSessionId(), ...fields };
  logger.info(event, payload);
  await postClientLog(payload);
}

export interface CrewFields {
  renderer: "webgpu" | "webgl2";
  city_id: string;
  building_id: string;
  /** The coding agent's session, not the browser's. */
  agent_session_id: string;
  truck_count: number;
  duration_ms: number;
}

export async function logCrew(event: CrewEvent, fields: CrewFields): Promise<void> {
  const payload = { event, browser: browserId(), session_id: getSessionId(), ...fields };
  logger.info(event, payload);
  await postClientLog(payload);
}

export interface WeatherFields {
  renderer: "webgpu" | "webgl2";
  city_id: string;
  weather: WeatherKind;
  time_of_day: TimeOfDay;
  mode: "random" | "pinned";
  next_change_ms: number | null;
}

export async function logWeather(fields: WeatherFields): Promise<void> {
  const payload = {
    event: "weather.changed",
    browser: browserId(),
    session_id: getSessionId(),
    ...fields,
  };
  logger.info("weather.changed", payload);
  await postClientLog(payload);
}

export async function logSettingsChanged(change: Partial<VisualSettings>): Promise<void> {
  const payload = {
    event: "visual_settings.changed",
    browser: browserId(),
    session_id: getSessionId(),
    ...change,
  };
  logger.info("visual_settings.changed", payload);
  await postClientLog(payload);
}
