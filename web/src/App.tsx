import { useEffect, useMemo, useRef, useState } from "react";
import { CityCanvas } from "./scene/CityCanvas";
import { detectRendererBackend } from "./scene/renderer/detect";
import type { RendererBackend } from "./scene/renderer/types";
import { createBenchmarkSnapshot } from "./scene/webgl2/benchmarkFixture";
import {
  benchmarkCountFromQuery,
  qualityFromQuery,
  type QualityTier,
} from "./scene/webgl2/perfBudget";
import { cityWsUrl } from "./lib/wsUrl";
import { DEMO_CITY_SNAPSHOT } from "./scene/webgl2/sceneModel";
import {
  createBuildingAnimationController,
  type Construction,
} from "./state/buildingAnimationController";
import { logAnimQueue, logCrew } from "./state/clientLogger";
import { useVisualSettings } from "./state/visualSettings";
import { createWsStore, type WsEnvelope, type WsState } from "./state/wsStore";
import { DemoMode } from "./ui/DemoMode";
import { LiveCitySwitcher } from "./ui/CitySwitcher";
import { DiffDrawer } from "./ui/DiffDrawer";
import { isDemoQuery } from "./ui/demoQuery";
import { Hud } from "./ui/Hud";
import { SettingsDrawer } from "./ui/SettingsDrawer";

type Animations = ReturnType<typeof createBuildingAnimationController>;

function rendererLabel(renderer: RendererBackend | null): string {
  if (renderer === "webgpu") return "WebGPU";
  if (renderer === "webgl2") return "WebGL 2.0";
  return "detecting renderer";
}

function hudCityName(name: string | undefined): string {
  if (!name) return "AgentCity";
  return name;
}

const NO_CONSTRUCTION: Construction = {
  cranes: {},
  sessions: {},
  lamps: [],
  growth: {},
  trucks: [],
};

interface AgentEventPayload {
  sessionId?: string;
  buildingId?: string;
}

function applyAgentEvent(animations: Animations, type: string, payload: AgentEventPayload) {
  const session = payload.sessionId ?? "";
  const id = payload.buildingId ?? "";
  if (type === "agent.intent") animations.agentIntent(id, session);
  else if (type === "agent.edited") animations.agentEdited(id, session);
  else if (type === "agent.idle") animations.agentIdle(session);
  else if (type === "agent.testing") animations.agentTesting(session);
}

function applyBuildingEvent(animations: Animations, event: WsEnvelope, state: WsState) {
  const payload = event.payload as { id?: string; buildingId?: string } | undefined;
  const id = payload?.buildingId ?? payload?.id ?? "";
  if (event.type === "building.updated") {
    const building = state.buildings.find((candidate) => candidate.id === id);
    if (building) {
      const shape = { loc: building.loc ?? 0, tier: building.tier };
      animations.updated(id, event.seq ?? 0, shape);
    }
  } else if (event.type === "building.test") {
    const test = state.tests[id];
    if (test) animations.testResult(id, event.seq ?? 0, test);
  }
}

function useCityConnection(renderer: RendererBackend | null) {
  const store = useMemo(
    () =>
      createWsStore({
        url: typeof window === "undefined" ? "ws://127.0.0.1/ws" : cityWsUrl(window.location),
      }),
    [],
  );
  const [city, setCity] = useState<WsState>(store.getState());
  const [testOverrides, setTestOverrides] = useState<WsState["tests"]>({});
  const [construction, setConstruction] = useState(NO_CONSTRUCTION);
  const rendererRef = useRef(renderer);
  rendererRef.current = renderer;

  useEffect(() => {
    let eventStarted = performance.now();
    const logContext = () => ({
      city_id: store.getState().cityId,
      renderer: rendererRef.current ?? ("webgl2" as const),
      duration_ms: Math.round(performance.now() - eventStarted),
    });
    const animations = createBuildingAnimationController(
      (event, fields) => {
        void logAnimQueue(event, { ...fields, ...logContext() });
      },
      (event, fields) => {
        void logCrew(event, { ...fields, ...logContext() });
      },
    );
    let needsReconnect = false;
    let lastCityId: string | null = null;
    let wasConnected = false;
    let ticker: number | null = null;
    let lastTick = 0;
    const publish = () => {
      setTestOverrides(animations.overrides());
      setConstruction(animations.construction());
    };
    const stopTicker = () => {
      if (ticker !== null) window.clearInterval(ticker);
      ticker = null;
    };
    const advanceClock = (): boolean => {
      if (ticker === null) return false;
      const now = performance.now();
      const changed = animations.advance(now - lastTick);
      lastTick = now;
      return changed;
    };
    const startTicker = () => {
      if (ticker !== null || !animations.hasWork()) return;
      lastTick = performance.now();
      ticker = window.setInterval(() => {
        if (advanceClock()) publish();
        if (!animations.hasWork()) stopTicker();
      }, 50);
    };
    const unsub = store.subscribe(() => {
      const next = store.getState();
      if (wasConnected && !next.connected) needsReconnect = true;
      wasConnected = next.connected;
      setCity(next);
    });
    const unsubEvents = store.subscribeEvents((event) => {
      eventStarted = performance.now();
      advanceClock();
      const next = store.getState();
      if (event.type === "city.snapshot") {
        const cityChanged = lastCityId !== null && lastCityId !== next.cityId;
        const restore = needsReconnect || cityChanged || lastCityId === null;
        if (cityChanged) animations.reset();
        else if (needsReconnect) animations.reconnect();
        needsReconnect = false;
        lastCityId = next.cityId;
        animations.snapshot(next.snapshotSeq, next.buildings);
        if (restore) {
          animations.restore(
            next.tests,
            next.buildings.map((building) => building.id),
          );
        }
      } else if (event.type.startsWith("agent.")) {
        applyAgentEvent(animations, event.type, event.payload ?? {});
      } else {
        applyBuildingEvent(animations, event, next);
      }
      publish();
      if (animations.hasWork()) startTicker();
      else stopTicker();
    });
    store.connect();
    return () => {
      unsub();
      unsubEvents();
      stopTicker();
      store.disconnect();
    };
  }, [store]);

  return { store, city, testOverrides, construction };
}

function useDetectedRenderer(): RendererBackend | null {
  const [renderer, setRenderer] = useState<RendererBackend | null>(null);

  useEffect(() => {
    let cancelled = false;
    void detectRendererBackend().then((result) => {
      if (!cancelled) setRenderer(result.renderer);
    });
    return () => {
      cancelled = true;
    };
  }, []);

  return renderer;
}

function AppHeader({ demo, renderer }: { demo: boolean; renderer: RendererBackend | null }) {
  if (demo) return <h1 className="sr-only">AgentCity</h1>;
  return (
    <header className="brand">
      <h1>AgentCity</h1>
      <p>Miniature Metropolis — {rendererLabel(renderer)}</p>
      <LiveCitySwitcher
        search={window.location.search}
        navigate={(search) => {
          window.location.search = search;
        }}
      />
    </header>
  );
}

function CityDiff({ city, onClose }: { city: WsState; onClose: () => void }) {
  return (
    <DiffDrawer
      open={city.diff !== null}
      buildingId={city.diff?.buildingId ?? ""}
      path={city.diff?.path ?? ""}
      mode={city.diff?.diff ? "git" : "preview"}
      preview={city.diff?.preview}
      hunks={city.diff?.diff ? [{ header: "diff", lines: city.diff.diff.split("\n") }] : undefined}
      onClose={onClose}
    />
  );
}

export function App() {
  const demo = useMemo(() => isDemoQuery(), []);
  const renderer = useDetectedRenderer();
  const { store, city, testOverrides, construction } = useCityConnection(renderer);
  const benchmarkCount = useMemo(
    () => benchmarkCountFromQuery(typeof window === "undefined" ? "" : window.location.search),
    [],
  );
  const visual = useVisualSettings(typeof window === "undefined" ? "" : window.location.search);
  const [qualityTier, setQualityTier] = useState<QualityTier>(
    () => qualityFromQuery(typeof window === "undefined" ? "" : window.location.search) ?? "high",
  );

  const benchmark = useMemo(
    () => (benchmarkCount ? createBenchmarkSnapshot(benchmarkCount) : null),
    [benchmarkCount],
  );

  // ?demo=1 uses the rich bundled Metropolis fixture so recordings show the
  // look; live scanned cities continue to stream over the websocket.
  const snapshot = useMemo(
    () =>
      benchmark ??
      (demo
        ? DEMO_CITY_SNAPSHOT
        : {
            name: city.cityName,
            cityId: city.cityId,
            grid: city.grid,
            districts: city.districts,
            buildings: city.buildings,
          }),
    [benchmark, demo, city.cityName, city.cityId, city.grid, city.districts, city.buildings],
  );

  return (
    <main className={`app app-scene${demo ? " app-demo" : ""}`}>
      <AppHeader demo={demo} renderer={renderer} />
      {renderer ? (
        <Hud
          cityName={hudCityName(snapshot.name)}
          buildingCount={snapshot.buildings.length}
          renderer={renderer}
          qualityTier={renderer === "webgl2" ? qualityTier : undefined}
          demo={demo}
        />
      ) : null}
      <SettingsDrawer settings={visual.settings} onChange={visual.update} />
      <DemoMode enabled={demo} />
      <div
        className="viewport"
        aria-label="city viewport"
        data-demo={demo ? "1" : "0"}
        data-renderer={renderer ?? "pending"}
      >
        {renderer ? (
          <CityCanvas
            renderer={renderer}
            snapshot={snapshot}
            tests={{ ...city.tests, ...testOverrides }}
            construction={construction}
            onPick={(buildingId) => {
              store.requestDiff(buildingId);
            }}
            onQualityChange={setQualityTier}
            settings={visual.settings}
            settingsReady={visual.ready}
          />
        ) : null}
      </div>
      <CityDiff
        city={city}
        onClose={() => {
          store.clearDiff();
        }}
      />
    </main>
  );
}
