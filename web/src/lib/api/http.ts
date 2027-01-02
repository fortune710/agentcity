/** HTTP requests live in this folder; the rest of the app reads through src/queries. */
import { ApiError } from "../apiError";

export async function getJson<T>(url: string, signal?: AbortSignal): Promise<T> {
  const res = await fetch(url, { signal });
  if (!res.ok) throw new ApiError(res.status);
  return (await res.json()) as T;
}

/** A change to something on a server; the reply's body is not needed. */
export async function send(url: string, init: RequestInit): Promise<void> {
  const res = await fetch(url, init);
  if (!res.ok) throw new ApiError(res.status);
}
