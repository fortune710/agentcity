import { queryOptions, useMutation, useQueryClient } from "@tanstack/react-query";
import { ApiError } from "../lib/apiError";
import { getCity, getMe, patchVisibility, postLogout } from "../lib/api/syncServer";
import { logger } from "../lib/logger";
import type { Visibility } from "../lib/remoteCity";

export const meQuery = queryOptions({
  queryKey: ["sync", "me"],
  queryFn: ({ signal }) => getMe(signal),
});

export function cityQuery(cityId: string) {
  return queryOptions({
    queryKey: ["sync", "city", cityId],
    meta: { city_id: cityId },
    queryFn: async ({ signal }) => {
      const started = performance.now();
      const city = await getCity(cityId, signal);
      logger.info("city_page.loaded", {
        city_id: cityId,
        visibility: city.visibility,
        building_count: city.snapshot.buildings.length,
        duration_ms: Math.round(performance.now() - started),
      });
      return city;
    },
  });
}

/** Changes who may see a city. onSignedOut is called when the sign-in has ended. */
export function useSetVisibility(cityId: string, onSignedOut: () => void) {
  const client = useQueryClient();
  return useMutation({
    mutationKey: ["sync", "visibility"],
    mutationFn: (visibility: Visibility) => patchVisibility(cityId, visibility),
    onSuccess: (_, visibility) => {
      client.setQueryData(cityQuery(cityId).queryKey, (city) => city && { ...city, visibility });
    },
    onError: (error) => {
      if (error instanceof ApiError && error.status === 401) onSignedOut();
    },
  });
}

/** onDone is called whether or not the server heard: the page looks again either way. */
export function useSignOut(onDone: () => void) {
  return useMutation({
    mutationKey: ["sync", "logout"],
    mutationFn: postLogout,
    onSettled: onDone,
  });
}
