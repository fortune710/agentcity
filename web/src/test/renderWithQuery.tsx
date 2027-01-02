import { QueryClientProvider, type QueryClient } from "@tanstack/react-query";
import { render } from "@testing-library/react";
import type { ReactElement, ReactNode } from "react";
import { createQueryClient } from "../queries/queryClient";

/** A provider for renderHook; each call gets a client of its own unless given one. */
export function queryWrapper(client: QueryClient = createQueryClient()) {
  return function Wrapper({ children }: { children: ReactNode }) {
    return <QueryClientProvider client={client}>{children}</QueryClientProvider>;
  };
}

export function renderWithQuery(ui: ReactElement, client: QueryClient = createQueryClient()) {
  return { ...render(ui, { wrapper: queryWrapper(client) }), client };
}
