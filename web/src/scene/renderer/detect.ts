import { logRendererFallbackTriggered, logRendererSelected } from "../../state/clientLogger";
import { isRendererBackend, type RendererBackend } from "./types";

export const ADAPTER_TIMEOUT_MS = 50;

export interface GpuAdapterProbe {
  requestAdapter: () => Promise<unknown>;
}

export interface DetectEnv {
  search?: string;
  gpu?: GpuAdapterProbe | null;
  hasWebGL2?: () => boolean;
  now?: () => number;
  timeoutMs?: number;
}

export interface DetectResult {
  renderer: RendererBackend;
  reason: string;
  fallback: boolean;
  duration_ms: number;
}

type AdapterOutcome = "ok" | "null" | "error" | "timeout";

function queryRenderer(search: string): RendererBackend | null {
  const raw = search.startsWith("?") ? search.slice(1) : search;
  const value = new URLSearchParams(raw).get("renderer");
  return isRendererBackend(value) ? value : null;
}

function readGpu(env: DetectEnv): GpuAdapterProbe | null {
  if ("gpu" in env) return env.gpu ?? null;
  if (typeof navigator === "undefined") return null;
  const gpu = (navigator as Navigator & { gpu?: GpuAdapterProbe }).gpu;
  return gpu ?? null;
}

function defaultHasWebGL2(): boolean {
  if (typeof document === "undefined") return false;
  try {
    const canvas = document.createElement("canvas");
    const getContext = canvas.getContext.bind(canvas) as (id: string) => RenderingContext | null;
    return getContext("webgl2") !== null;
  } catch {
    return false;
  }
}

async function probeAdapter(gpu: GpuAdapterProbe, timeoutMs: number): Promise<AdapterOutcome> {
  let timer: ReturnType<typeof setTimeout> | undefined;
  try {
    return await Promise.race([
      gpu.requestAdapter().then((adapter) => (adapter ? ("ok" as const) : ("null" as const))),
      new Promise<AdapterOutcome>((resolve) => {
        timer = setTimeout(() => {
          resolve("timeout");
        }, timeoutMs);
      }),
    ]);
  } catch {
    return "error";
  } finally {
    if (timer !== undefined) clearTimeout(timer);
  }
}

function reasonForAdapter(outcome: AdapterOutcome, gpuPresent: boolean): string {
  if (!gpuPresent) return "webgpu_absent";
  switch (outcome) {
    case "ok":
      return "webgpu_available";
    case "null":
      return "adapter_null";
    case "error":
      return "adapter_error";
    case "timeout":
      return "adapter_timeout";
  }
}

async function emitSelection(result: DetectResult): Promise<void> {
  await logRendererSelected({
    renderer: result.renderer,
    reason: result.reason,
    duration_ms: result.duration_ms,
  });
  if (result.fallback) {
    await logRendererFallbackTriggered({
      renderer: result.renderer,
      reason: result.reason,
      duration_ms: result.duration_ms,
    });
  }
}

function finish(
  renderer: RendererBackend,
  reason: string,
  fallback: boolean,
  started: number,
  now: () => number,
): DetectResult {
  return {
    renderer,
    reason,
    fallback,
    duration_ms: Math.max(0, Math.round(now() - started)),
  };
}

/** Probe WebGPU, honor `?renderer=`, and fall back to WebGL 2.0 on failure. */
export async function detectRendererBackend(env: DetectEnv = {}): Promise<DetectResult> {
  const now = env.now ?? (() => performance.now());
  const started = now();
  const search = env.search ?? (typeof window === "undefined" ? "" : window.location.search);
  const override = queryRenderer(search);
  const hasWebGL2 = env.hasWebGL2 ?? defaultHasWebGL2;
  const timeoutMs = env.timeoutMs ?? ADAPTER_TIMEOUT_MS;

  if (override === "webgl2") {
    const result = finish("webgl2", "query_override", false, started, now);
    await emitSelection(result);
    return result;
  }

  const gpu = readGpu(env);
  const outcome = gpu ? await probeAdapter(gpu, timeoutMs) : "null";
  const webgpuOk = outcome === "ok";

  if (webgpuOk) {
    const reason = override === "webgpu" ? "query_override" : "webgpu_available";
    const result = finish("webgpu", reason, false, started, now);
    await emitSelection(result);
    return result;
  }

  const gpuReason = reasonForAdapter(outcome, gpu !== null);
  const reason = hasWebGL2() ? gpuReason : "neither_available";
  const result = finish("webgl2", reason, true, started, now);
  await emitSelection(result);
  return result;
}
