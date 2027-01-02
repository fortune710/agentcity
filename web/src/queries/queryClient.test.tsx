import { onlineManager, useQuery } from "@tanstack/react-query";
import { renderHook, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ApiError } from "../lib/apiError";
import { logger } from "../lib/logger";
import { queryWrapper } from "../test/renderWithQuery";

afterEach(() => {
  onlineManager.setOnline(true);
  vi.restoreAllMocks();
});

const read = (queryFn: () => Promise<number>) =>
  renderHook(() => useQuery({ queryKey: ["local", "cities"], queryFn }), {
    wrapper: queryWrapper(),
  });

describe("createQueryClient", () => {
  // The local server is on this machine: losing the internet must not pause it.
  it("keeps asking while the browser is offline", async () => {
    onlineManager.setOnline(false);
    const { result } = read(() => Promise.resolve(1));
    await waitFor(() => {
      expect(result.current.data).toBe(1);
    });
  });

  it("reads once and says which read failed", async () => {
    const warn = vi.spyOn(logger, "warn");
    const queryFn = vi.fn(() => Promise.reject(new ApiError(503)));
    const { result } = read(queryFn);
    await waitFor(() => {
      expect(result.current.isError).toBe(true);
    });
    expect(queryFn).toHaveBeenCalledTimes(1);
    expect(warn.mock.calls).toEqual([["api.query_failed", { query: "local.cities", status: 503 }]]);
  });
});
