import { queryOptions } from "@tanstack/react-query";
import { getLiveCities, getPreferences } from "../lib/api/localServer";

export const liveCitiesQuery = queryOptions({
  queryKey: ["local", "cities"],
  queryFn: ({ signal }) => getLiveCities(signal),
});

export const preferencesQuery = queryOptions({
  queryKey: ["local", "preferences"],
  queryFn: ({ signal }) => getPreferences(signal),
});
