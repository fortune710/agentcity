import { afterEach, describe, expect, it, vi } from "vitest";
import { resetClientLogger } from "../../state/clientLogger";
import { detectRendererBackend, type DetectEnv } from "./detect";

function postedEvents(fetchMock: ReturnType<typeof vi.fn>): Record<string, unknown>[] {
  return fetchMock.mock.calls.map((call) => {
    const init = call[1] as RequestInit;
    const raw = typeof init.body === "string" ? init.body : "";
    return JSON.parse(raw) as Record<string, unknown>;
  });
}

function env(overrides: DetectEnv = {}): DetectEnv {
  return {
    search: "",
    gpu: null,
    hasWebGL2: () => true,
    timeoutMs: 50,
    ...overrides,
  };
}

function assertRendererLogs(
  events: Record<string, unknown>[],
  renderer: string,
  reason: string,
  fallback: boolean,
): void {
  const selected = events.find((event) => event.event === "renderer.selected");
  expect(selected).toBeDefined();
  expect(selected?.renderer).toBe(renderer);
  expect(selected?.browser).toBe("chromium");
  expect(selected?.reason).toBe(reason);
  expect(typeof selected?.session_id).toBe("string");
  expect(typeof selected?.duration_ms).toBe("number");

  const fallbackEvent = events.find((event) => event.event === "renderer.fallback_triggered");
  if (!fallback) {
    expect(fallbackEvent).toBeUndefined();
    return;
  }
  expect(fallbackEvent).toBeDefined();
  expect(fallbackEvent?.renderer).toBe("webgl2");
  expect(fallbackEvent?.browser).toBe("chromium");
  expect(fallbackEvent?.reason).toBe(reason);
  expect(typeof fallbackEvent?.session_id).toBe("string");
  expect(typeof fallbackEvent?.duration_ms).toBe("number");
}

describe("detectRendererBackend", () => {
  afterEach(() => {
    resetClientLogger();
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
  });

  it.each([
    {
      name: "WebGPU available",
      input: env({
        gpu: { requestAdapter: () => Promise.resolve({ name: "gpu" }) },
      }),
      renderer: "webgpu",
      reason: "webgpu_available",
      fallback: false,
    },
    {
      name: "WebGPU absent",
      input: env({ gpu: null }),
      renderer: "webgl2",
      reason: "webgpu_absent",
      fallback: true,
    },
    {
      name: "requestAdapter returns null",
      input: env({
        gpu: { requestAdapter: () => Promise.resolve(null) },
      }),
      renderer: "webgl2",
      reason: "adapter_null",
      fallback: true,
    },
    {
      name: "requestAdapter throws",
      input: env({
        gpu: {
          requestAdapter: () => Promise.reject(new Error("gpu failed")),
        },
      }),
      renderer: "webgl2",
      reason: "adapter_error",
      fallback: true,
    },
    {
      name: "?renderer=webgl2 override",
      input: env({
        search: "?renderer=webgl2",
        gpu: { requestAdapter: () => Promise.resolve({ name: "gpu" }) },
      }),
      renderer: "webgl2",
      reason: "query_override",
      fallback: false,
    },
    {
      name: "neither WebGPU nor WebGL2 available",
      input: env({ gpu: null, hasWebGL2: () => false }),
      renderer: "webgl2",
      reason: "neither_available",
      fallback: true,
    },
  ] as const)("selects $renderer when $name", async ({ input, renderer, reason, fallback }) => {
    const fetchMock = vi.fn().mockResolvedValue({ ok: true, status: 202 });
    vi.stubGlobal("fetch", fetchMock);
    vi.stubGlobal("navigator", { userAgent: "Mozilla/5.0 Chrome/120.0.0.0" });

    const result = await detectRendererBackend(input);

    expect(result.renderer).toBe(renderer);
    expect(result.reason).toBe(reason);
    expect(result.fallback).toBe(fallback);
    expect(result.duration_ms).toBeGreaterThanOrEqual(0);
    assertRendererLogs(postedEvents(fetchMock), renderer, reason, fallback);
  });
});

describe("detectRendererBackend query and timeout", () => {
  afterEach(() => {
    resetClientLogger();
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
  });

  it("honors ?renderer=webgpu when an adapter is available", async () => {
    const fetchMock = vi.fn().mockResolvedValue({ ok: true, status: 202 });
    vi.stubGlobal("fetch", fetchMock);
    vi.stubGlobal("navigator", { userAgent: "Mozilla/5.0 Chrome/120.0.0.0" });

    const result = await detectRendererBackend(
      env({
        search: "?renderer=webgpu",
        gpu: { requestAdapter: () => Promise.resolve({ name: "gpu" }) },
      }),
    );

    expect(result.renderer).toBe("webgpu");
    expect(result.reason).toBe("query_override");
    expect(result.fallback).toBe(false);
  });

  it("falls back to WebGL2 when ?renderer=webgpu but the adapter is missing", async () => {
    const fetchMock = vi.fn().mockResolvedValue({ ok: true, status: 202 });
    vi.stubGlobal("fetch", fetchMock);
    vi.stubGlobal("navigator", { userAgent: "Mozilla/5.0 Chrome/120.0.0.0" });

    const result = await detectRendererBackend(
      env({
        search: "?renderer=webgpu",
        gpu: { requestAdapter: () => Promise.resolve(null) },
      }),
    );

    expect(result.renderer).toBe("webgl2");
    expect(result.fallback).toBe(true);
    const events = postedEvents(fetchMock);
    expect(events.some((event) => event.event === "renderer.fallback_triggered")).toBe(true);
  });

  it("falls back when requestAdapter exceeds the timeout guard", async () => {
    const fetchMock = vi.fn().mockResolvedValue({ ok: true, status: 202 });
    vi.stubGlobal("fetch", fetchMock);
    vi.stubGlobal("navigator", { userAgent: "Mozilla/5.0 Chrome/120.0.0.0" });

    const result = await detectRendererBackend(
      env({
        timeoutMs: 20,
        gpu: {
          requestAdapter: () =>
            new Promise(() => {
              /* never resolves */
            }),
        },
      }),
    );

    expect(result.renderer).toBe("webgl2");
    expect(result.reason).toBe("adapter_timeout");
    expect(result.fallback).toBe(true);
    expect(result.duration_ms).toBeLessThan(50);
  });
});
