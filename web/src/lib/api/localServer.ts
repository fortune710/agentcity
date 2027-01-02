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

/** Telemetry the page hands to the server. Nothing reads the reply. */
export async function sendClientLog(payload: Record<string, unknown>): Promise<void> {
  await fetch("/api/client-logs", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(payload),
  });
}
