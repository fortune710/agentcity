import { MutationCache, QueryCache, QueryClient } from "@tanstack/react-query";
import { ApiError } from "../lib/apiError";
import { logger } from "../lib/logger";

const statusOf = (error: unknown) => (error instanceof ApiError ? error.status : 0);

/** How every read of a server behaves: asked once, then kept until something says otherwise. */
export function createQueryClient(): QueryClient {
  return new QueryClient({
    queryCache: new QueryCache({
      onError: (error, query) => {
        logger.warn("api.query_failed", {
          ...query.meta,
          query: query.queryKey.slice(0, 2).join("."),
          status: statusOf(error),
        });
      },
    }),
    mutationCache: new MutationCache({
      onError: (error, _variables, _context, mutation) => {
        logger.warn("api.mutation_failed", {
          mutation: mutation.options.mutationKey?.join("."),
          status: statusOf(error),
        });
      },
    }),
    defaultOptions: {
      queries: {
        // The local server is on this machine: losing the internet must not pause it.
        networkMode: "always",
        retry: false,
        staleTime: Infinity,
        refetchOnWindowFocus: false,
        refetchOnReconnect: false,
      },
      mutations: { networkMode: "always" },
    },
  });
}
