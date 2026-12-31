export interface SnapshotBuilding {
  id: string;
  path?: string;
  language: string;
  tier: string;
  loc?: number;
  lotStatus?: string;
}
export interface WsEnvelope {
  type: string;
  seq?: number;
  snapshotSeq?: number;
  payload?: unknown;
}
export interface WsState {
  connected: boolean;
  snapshotSeq: number;
  lastSeq: number;
  cityName: string;
  buildings: SnapshotBuilding[];
}
export function createWsStore(options: {
  url: string;
  WebSocketImpl?: typeof WebSocket;
  reconnectMs?: number;
}) {
  const SocketImpl = options.WebSocketImpl ?? WebSocket;
  const reconnectMs = options.reconnectMs ?? 500;
  const listeners = new Set<() => void>();
  let socket: WebSocket | null = null;
  let timer: ReturnType<typeof setTimeout> | null = null;
  let closedByUser = false;
  let state: WsState = {
    connected: false,
    snapshotSeq: 0,
    lastSeq: 0,
    cityName: "",
    buildings: [],
  };
  const setState = (patch: Partial<WsState>) => {
    state = { ...state, ...patch };
    listeners.forEach((fn) => {
      fn();
    });
  };
  const applyEvent = (env: WsEnvelope) => {
    if (env.type === "city.snapshot") {
      const payload = (env.payload ?? {}) as { name?: string; buildings?: SnapshotBuilding[] };
      const snapshotSeq = env.snapshotSeq ?? env.seq ?? 0;
      setState({
        snapshotSeq,
        lastSeq: env.seq ?? snapshotSeq,
        cityName: payload.name ?? "",
        buildings: payload.buildings ?? [],
      });
      return;
    }
    const seq = env.seq ?? 0;
    if (seq <= state.snapshotSeq) return;
    if (env.type === "building.updated") {
      const p = env.payload as {
        buildingId: string;
        newLoc?: number;
        language?: string;
        tier?: string;
      };
      setState({
        lastSeq: seq,
        buildings: state.buildings.map((b) =>
          b.id === p.buildingId
            ? {
                ...b,
                loc: p.newLoc ?? b.loc,
                language: p.language ?? b.language,
                tier: p.tier ?? b.tier,
              }
            : b,
        ),
      });
      return;
    }
    setState({ lastSeq: seq });
  };
  const connect = () => {
    closedByUser = false;
    socket = new SocketImpl(options.url);
    socket.onopen = () => {
      setState({ connected: true });
    };
    socket.onmessage = (ev) => {
      try {
        applyEvent(JSON.parse(String(ev.data)) as WsEnvelope);
      } catch {
        /* ignore malformed frames */
      }
    };
    socket.onclose = () => {
      setState({ connected: false });
      if (!closedByUser && !timer)
        timer = setTimeout(() => {
          timer = null;
          connect();
        }, reconnectMs);
    };
  };
  return {
    connect,
    disconnect() {
      closedByUser = true;
      if (timer) clearTimeout(timer);
      timer = null;
      socket?.close();
      socket = null;
      setState({ connected: false });
    },
    requestDiff(buildingId: string) {
      socket?.send(JSON.stringify({ type: "diff.request", payload: { buildingId } }));
    },
    getState: () => state,
    subscribe(listener: () => void) {
      listeners.add(listener);
      return () => listeners.delete(listener);
    },
  };
}
