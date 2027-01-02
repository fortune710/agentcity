/** What a synced city is, and the addresses that lead to one. */
import type { CitySnapshotInput } from "../scene/webgl2/sceneModel";

export type Visibility = "private" | "public";
export type Refusal = 401 | 403 | 404;

export interface RemoteCity {
  name: string;
  visibility: Visibility;
  verification: string;
  role: string;
  version: number;
  snapshot: CitySnapshotInput;
  /** File sizes by building id, which the scene has no use for. */
  bytes: Record<string, number>;
}

export type CityLoad =
  { status: "ok"; city: RemoteCity } | { status: "denied"; code: Refusal } | { status: "error" };

export function cityIdFromPath(pathname: string): string | null {
  return /^\/c\/(cty_[0-9a-f]{24})\/?$/.exec(pathname)?.[1] ?? null;
}

export function signInHref(cityId: string): string {
  return `/v1/auth/github/login?next=/c/${cityId}`;
}
