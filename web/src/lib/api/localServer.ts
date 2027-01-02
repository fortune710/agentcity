/** Requests to the server on this machine, `agentcity up` or the daemon. */
import { type CityOption, liveCities } from "../cities";
import { getJson } from "./http";

/** The cities being served that the page can switch to. */
export async function getLiveCities(signal?: AbortSignal): Promise<CityOption[]> {
  return liveCities(await getJson<unknown>("/api/cities", signal));
}

/** Optional `~/.config/agentcity/config.yaml` defaults. */
export function getPreferences(signal?: AbortSignal): Promise<unknown> {
  return getJson<unknown>("/api/preferences", signal);
}
