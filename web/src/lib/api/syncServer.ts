/** Requests to the sync server, which serves the city pages. */
import type { SceneBuildingInput, SceneDistrictInput } from "../../scene/webgl2/sceneModel";
import { ApiError } from "../apiError";
import type { RemoteCity, Visibility } from "../remoteCity";
import { getJson, send } from "./http";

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
  const outline = await getJson<Outline>(`${base}?buildings=none`, signal);
  const buildings: SceneBuildingInput[] = [];
  const bytes: Record<string, number> = {};
  let after = "";
  do {
    const url = `${base}/buildings?after=${encodeURIComponent(after)}`;
    const page = await getJson<Page>(url, signal);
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

/** The whole city: the outline and every page of buildings, all of one version. */
export async function getCity(cityId: string, signal?: AbortSignal): Promise<RemoteCity> {
  for (let attempt = 0; attempt < ATTEMPTS; attempt++) {
    const city = await readOnce(`/v1/cities/${cityId}`, signal);
    if (city) return { ...city, snapshot: { ...city.snapshot, cityId } };
  }
  throw new Error("the city changed each time it was read");
}

/** The signed-in user's name, or null. */
export async function getMe(signal?: AbortSignal): Promise<string | null> {
  try {
    return (await getJson<{ username: string }>("/v1/auth/me", signal)).username;
  } catch (err) {
    if (err instanceof ApiError && err.status === 401) return null;
    throw err;
  }
}

export function patchVisibility(cityId: string, visibility: Visibility): Promise<void> {
  return send(`/v1/cities/${cityId}/visibility`, {
    method: "PATCH",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ visibility }),
  });
}

export function postLogout(): Promise<void> {
  return send("/v1/auth/logout", { method: "POST" });
}
