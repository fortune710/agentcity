import { logger } from "../lib/logger";

export interface SceneInitializedFields {
  renderer: "webgpu" | "webgl2";
  city_id: string;
  building_count: number;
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

export async function logSceneInitialized(fields: SceneInitializedFields): Promise<void> {
  const payload = {
    event: "renderer.scene_initialized",
    renderer: fields.renderer,
    browser: detectBrowser(typeof navigator === "undefined" ? "" : navigator.userAgent),
    session_id: getSessionId(),
    city_id: fields.city_id,
    building_count: fields.building_count,
    duration_ms: fields.duration_ms,
  };
  logger.info("renderer.scene_initialized", payload);
  await postClientLog(payload);
}

export interface RendererSelectionFields {
  renderer: "webgpu" | "webgl2";
  reason: string;
  duration_ms: number;
}

function rendererSelectionPayload(
  event: "renderer.selected" | "renderer.fallback_triggered",
  fields: RendererSelectionFields,
): Record<string, unknown> {
  return {
    event,
    renderer: fields.renderer,
    browser: detectBrowser(typeof navigator === "undefined" ? "" : navigator.userAgent),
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
