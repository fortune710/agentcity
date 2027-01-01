export interface SnapshotPos {
  x: number;
  z: number;
}
export interface SnapshotFootprint {
  w: number;
  d: number;
}
export interface SnapshotBuilding {
  id: string;
  path?: string;
  districtId?: string;
  language: string;
  tier: string;
  loc?: number;
  lotStatus?: string;
  pos?: SnapshotPos;
  footprint?: SnapshotFootprint;
}
export interface SnapshotDistrict {
  id: string;
  path?: string;
  bounds: { x: number; z: number; w: number; d: number };
  spareLots?: { x: number; z: number; w: number; d: number }[];
}
export interface BuildingTestState {
  status: "pass" | "fail" | "unknown";
  previous: "pass" | "fail" | "unknown" | null;
  staleSinceEdit: boolean;
}
export interface DiffState {
  buildingId: string;
  path: string;
  preview?: string;
  diff?: string;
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
  cityId: string;
  grid: { unit: number; roadWidth: number };
  districts: SnapshotDistrict[];
  buildings: SnapshotBuilding[];
  tests: Record<string, BuildingTestState>;
  diff: DiffState | null;
}

function asStatus(value: unknown): "pass" | "fail" | "unknown" {
  if (value === "pass" || value === "fail") return value;
  return "unknown";
}

export function createWsStore(options: {
  url: string;
  WebSocketImpl?: typeof WebSocket;
  reconnectMs?: number;
}) {
  const SocketImpl = options.WebSocketImpl ?? WebSocket;
  const reconnectMs = options.reconnectMs ?? 500;
  const listeners = new Set<() => void>();
  const eventListeners = new Set<(event: WsEnvelope) => void>();
  let socket: WebSocket | null = null;
  let timer: ReturnType<typeof setTimeout> | null = null;
  let closedByUser = false;
  let awaitingSnapshot = true;
  let state: WsState = {
    connected: false,
    snapshotSeq: 0,
    lastSeq: 0,
    cityName: "",
    cityId: "",
    grid: { unit: 1, roadWidth: 2 },
    districts: [],
    buildings: [],
    tests: {},
    diff: null,
  };
  const setState = (patch: Partial<WsState>) => {
    state = { ...state, ...patch };
    listeners.forEach((fn) => {
      fn();
    });
  };
  const notifyEvent = (event: WsEnvelope) => {
    eventListeners.forEach((listener) => {
      listener(event);
    });
  };
  const applyEvent = (env: WsEnvelope) => {
    if (env.type === "city.snapshot") {
      const snapshotSeq = env.snapshotSeq ?? env.seq ?? 0;
      if (!awaitingSnapshot && snapshotSeq <= state.lastSeq) return;
      awaitingSnapshot = false;
      const payload = (env.payload ?? {}) as {
        name?: string;
        cityId?: string;
        grid?: { unit: number; roadWidth: number };
        districts?: SnapshotDistrict[];
        buildings?: SnapshotBuilding[];
      };
      const cityId = payload.cityId ?? "";
      const cityChanged = cityId !== state.cityId;
      setState({
        snapshotSeq,
        lastSeq: env.seq ?? snapshotSeq,
        cityName: payload.name ?? "",
        cityId,
        grid: payload.grid ?? { unit: 1, roadWidth: 2 },
        districts: payload.districts ?? [],
        buildings: payload.buildings ?? [],
        ...(cityChanged ? { tests: {}, diff: null } : {}),
      });
      notifyEvent(env);
      return;
    }
    const seq = env.seq ?? 0;
    if (awaitingSnapshot || seq <= state.lastSeq) return;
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
      notifyEvent(env);
      return;
    }
    if (env.type === "building.test") {
      const p = env.payload as {
        id?: string;
        buildingId?: string;
        status?: string;
        previous?: string | null;
        staleSinceEdit?: boolean;
      };
      const id = p.buildingId ?? p.id ?? "";
      setState({
        lastSeq: seq,
        tests: {
          ...state.tests,
          [id]: {
            status: asStatus(p.status),
            previous: p.previous === undefined || p.previous === null ? null : asStatus(p.previous),
            staleSinceEdit: Boolean(p.staleSinceEdit),
          },
        },
      });
      notifyEvent(env);
      return;
    }
    if (env.type === "diff.response") {
      const p = env.payload as DiffState;
      setState({
        lastSeq: seq,
        diff: {
          buildingId: p.buildingId,
          path: p.path,
          preview: p.preview,
          diff: p.diff,
        },
      });
      notifyEvent(env);
      return;
    }
    setState({ lastSeq: seq });
    notifyEvent(env);
  };
  const connect = () => {
    closedByUser = false;
    awaitingSnapshot = true;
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
    clearDiff() {
      setState({ diff: null });
    },
    getState: () => state,
    subscribe(listener: () => void) {
      listeners.add(listener);
      return () => listeners.delete(listener);
    },
    subscribeEvents(listener: (event: WsEnvelope) => void) {
      eventListeners.add(listener);
      return () => eventListeners.delete(listener);
    },
  };
}
