/** Reading and sharing a synced city on the sync server. */
import type {
  CitySnapshotInput,
  SceneBuildingInput,
  SceneDistrictInput,
} from "../scene/webgl2/sceneModel";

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

interface Outline {
  name: string;
  visibility: Visibility;
  verification: string;
  role: string;
  version: number;
  document: {
    grid?: { unit: number; roadWidth: number };
    districts?: Record<string, SceneDistrictInput>;
  };
}

interface RemoteBuilding {
  id: string;
  path: string | null;
  districtId: string;
  pos: { x: number; z: number };
  footprint: { w: number; d: number };
  lotStatus: string;
  metrics: { loc: number; bytes: number; language: string; tier: string };
}

interface Page {
  version: number;
  buildings: Record<string, RemoteBuilding>;
  next: string;
}

/** A city that changes this often while it is read is left for later. */
const ATTEMPTS = 3;

export function cityIdFromPath(pathname: string): string | null {
  return /^\/c\/(cty_[0-9a-f]{24})$/.exec(pathname)?.[1] ?? null;
}

class Refused extends Error {
  constructor(readonly status: number) {
    super("refused");
  }
}

async function read<T>(url: string, signal?: AbortSignal): Promise<T> {
  const res = await fetch(url, { signal });
  if (!res.ok) throw new Refused(res.status);
  return (await res.json()) as T;
}

function sceneBuilding(b: RemoteBuilding): SceneBuildingInput {
  return {
    id: b.id,
    path: b.path ?? undefined,
    districtId: b.districtId,
    pos: b.pos,
    footprint: b.footprint,
    lotStatus: b.lotStatus,
    language: b.metrics.language,
    tier: b.metrics.tier,
    loc: b.metrics.loc,
  };
}

/** One pass over the city, or null when it changed part of the way through. */
async function readOnce(base: string, signal?: AbortSignal): Promise<RemoteCity | null> {
  const outline = await read<Outline>(`${base}?buildings=none`, signal);
  const buildings: SceneBuildingInput[] = [];
  const bytes: Record<string, number> = {};
  let after = "";
  do {
    const url = `${base}/buildings?after=${encodeURIComponent(after)}`;
    const page = await read<Page>(url, signal);
    if (page.version !== outline.version) return null;
    for (const building of Object.values(page.buildings)) {
      buildings.push(sceneBuilding(building));
      // A moved file leaves an empty lot that has its id and no size.
      if (building.lotStatus !== "empty") bytes[building.id] = building.metrics.bytes;
    }
    after = page.next;
  } while (after !== "");
  const { name, visibility, verification, role, version, document } = outline;
  const districts = Object.values(document.districts ?? {});
  return {
    name,
    visibility,
    verification,
    role,
    version,
    bytes,
    snapshot: { name, grid: document.grid, districts, buildings },
  };
}

export async function loadCity(cityId: string, signal?: AbortSignal): Promise<CityLoad> {
  try {
    for (let attempt = 0; attempt < ATTEMPTS; attempt++) {
      const city = await readOnce(`/v1/cities/${cityId}`, signal);
      if (city) return { status: "ok", city: { ...city, snapshot: { ...city.snapshot, cityId } } };
    }
  } catch (err) {
    const status = err instanceof Refused ? err.status : 0;
    if (status === 401 || status === 403 || status === 404) {
      return { status: "denied", code: status };
    }
  }
  return { status: "error" };
}

/** Returns the HTTP status, or 0 when the server could not be reached. */
export async function setVisibility(cityId: string, visibility: Visibility): Promise<number> {
  try {
    const res = await fetch(`/v1/cities/${cityId}/visibility`, {
      method: "PATCH",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ visibility }),
    });
    return res.status;
  } catch {
    return 0;
  }
}

/** The signed-in user's name, or null. */
export async function whoAmI(signal?: AbortSignal): Promise<string | null> {
  try {
    return (await read<{ username: string }>("/v1/auth/me", signal)).username;
  } catch {
    return null;
  }
}

export async function signOut(): Promise<void> {
  await fetch("/v1/auth/logout", { method: "POST" }).catch(() => undefined);
}

export function signInHref(cityId: string): string {
  return `/v1/auth/github/login?next=/c/${cityId}`;
}
