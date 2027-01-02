import { useEffect, useMemo, useSyncExternalStore } from "react";
import { presenceUrl } from "../lib/wsUrl";
import { createPresenceStore, type Teammate } from "../state/presenceStore";

const nobody: readonly Teammate[] = [];
const noSubscription = () => () => undefined;
const noTeammates = () => nobody;

/**
 * Who else is in the city. self is null for a visitor, who takes no part.
 * onAccessEnded must keep its identity, or the connection is made anew.
 */
export function usePresence(cityId: string, self: string | null, onAccessEnded: () => void) {
  const store = useMemo(
    () =>
      self
        ? createPresenceStore(presenceUrl(window.location, cityId), self, WebSocket, onAccessEnded)
        : null,
    [cityId, self, onAccessEnded],
  );
  useEffect(() => {
    store?.connect();
    return () => {
      store?.close();
    };
  }, [store]);
  const teammates = useSyncExternalStore(
    store?.subscribe ?? noSubscription,
    store?.getSnapshot ?? noTeammates,
  );
  return { teammates, move: store?.move };
}
