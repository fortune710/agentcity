import { type UseQueryResult, useQuery, useQueryClient } from "@tanstack/react-query";
import { useCallback } from "react";
import { ApiError } from "../lib/apiError";
import type { CityLoad, RemoteCity } from "../lib/remoteCity";
import { cityQuery, meQuery, useSetVisibility, useSignOut } from "../queries/syncServer";

export type PageLoad = CityLoad | { status: "loading" };

function pageLoad({ data, error }: UseQueryResult<RemoteCity>): PageLoad {
  // A refusal wins over a city read earlier: it is no longer theirs to see.
  if (error) {
    const code = error instanceof ApiError ? error.status : 0;
    return code === 401 || code === 403 || code === 404
      ? { status: "denied", code }
      : { status: "error" };
  }
  return data ? { status: "ok", city: data } : { status: "loading" };
}

/** What a city page knows, and what can be done from it. */
export function useCityPage(cityId: string) {
  const client = useQueryClient();
  const city = useQuery(cityQuery(cityId));
  const me = useQuery(meQuery);

  // Drops all that was read from the sync server: none of it outlives its sign-in.
  const reload = useCallback(() => {
    void client.resetQueries({ queryKey: ["sync"] });
  }, [client]);

  const visibility = useSetVisibility(cityId, reload);
  const signOut = useSignOut(reload);
  const signInEnded = visibility.error instanceof ApiError && visibility.error.status === 401;

  return {
    load: pageLoad(city),
    user: me.data ?? null,
    reload,
    share: visibility.mutate,
    shareFailed: visibility.isError && !signInEnded,
    leave: () => {
      signOut.mutate();
    },
  };
}
