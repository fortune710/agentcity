interface PageLocation {
  protocol: string;
  host: string;
  search: string;
}

/** The live-update socket of the city that the page address asks for. */
export function cityWsUrl(page: PageLocation): string {
  const proto = page.protocol === "https:" ? "wss" : "ws";
  const city = new URLSearchParams(page.search).get("city");
  const query = city ? `?${new URLSearchParams({ city }).toString()}` : "";
  return `${proto}://${page.host}/ws${query}`;
}

/** The socket that says who else is looking at a synced city. */
export function presenceUrl(page: PageLocation, cityId: string): string {
  const proto = page.protocol === "https:" ? "wss" : "ws";
  return `${proto}://${page.host}/v1/cities/${cityId}/ws`;
}
