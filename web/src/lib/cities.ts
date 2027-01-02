export interface CityOption {
  id: string;
  name: string;
  path: string;
}

/** The cities of an /api/cities reply that the page can switch to. */
export function liveCities(body: unknown): CityOption[] {
  if (!Array.isArray(body)) return [];
  return (body as Partial<CityOption & { live: boolean }>[]).flatMap((city) =>
    city.live === true && city.id && city.name
      ? [{ id: city.id, name: city.name, path: city.path ?? "" }]
      : [],
  );
}

/** The query that opens another city, keeping the rest of the page address. */
export function citySearch(search: string, id: string): string {
  const query = new URLSearchParams(search);
  query.set("city", id);
  return `?${query.toString()}`;
}

export async function fetchLiveCities(): Promise<CityOption[]> {
  const response = await fetch("/api/cities");
  return response.ok ? liveCities(await response.json()) : [];
}
