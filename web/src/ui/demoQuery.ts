export function isDemoQuery(
  search = typeof window !== "undefined" ? window.location.search : "",
): boolean {
  const params = new URLSearchParams(search);
  return params.get("demo") === "1" || params.get("demo") === "true";
}
