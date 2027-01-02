import { App } from "./App";
import { cityIdFromPath } from "./lib/remoteCity";
import { CityPage } from "./pages/CityPage";
import { NoCity } from "./pages/NoCity";

/**
 * Chooses the screen for an address. The only one with a page of its own is a
 * synced city's. Elsewhere the hosted site has no local server to show.
 */
export function Root({ pathname, hosted }: { pathname: string; hosted: boolean }) {
  const cityId = cityIdFromPath(pathname);
  if (cityId) return <CityPage cityId={cityId} />;
  return hosted ? <NoCity /> : <App />;
}
