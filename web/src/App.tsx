import { useEffect, useMemo, useState } from "react";
import { CityCanvas } from "./scene/CityCanvas";
import { detectRendererBackend } from "./scene/renderer/detect";
import type { RendererBackend } from "./scene/renderer/types";
import { createBenchmarkSnapshot } from "./scene/webgl2/benchmarkFixture";
import {
  benchmarkCountFromQuery,
  qualityFromQuery,
  type QualityTier,
} from "./scene/webgl2/perfBudget";
import { DEMO_CITY_SNAPSHOT } from "./scene/webgl2/sceneModel";
import { createWsStore, type WsState } from "./state/wsStore";
import { DemoMode } from "./ui/DemoMode";
import { DiffDrawer } from "./ui/DiffDrawer";
import { isDemoQuery } from "./ui/demoQuery";
import { Hud } from "./ui/Hud";

function wsUrl(): string {
  const proto = window.location.protocol === "https:" ? "wss" : "ws";
  return `${proto}://${window.location.host}/ws`;
}

function rendererLabel(renderer: RendererBackend | null): string {
  if (renderer === "webgpu") return "WebGPU";
  if (renderer === "webgl2") return "WebGL 2.0";
  return "detecting renderer";
}

function hudCityName(name: string | undefined): string {
  if (!name) return "AgentCity";
  return name;
}

function useCityConnection() {
  const store = useMemo(
    () =>
      createWsStore({
        url: typeof window === "undefined" ? "ws://127.0.0.1/ws" : wsUrl(),
      }),
    [],
  );
  const [city, setCity] = useState<WsState>(store.getState());

  useEffect(() => {
    const unsub = store.subscribe(() => {
      setCity(store.getState());
    });
    store.connect();
    return () => {
      unsub();
      store.disconnect();
    };
  }, [store]);

  return { store, city };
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
  const { store, city } = useCityConnection();
  const renderer = useDetectedRenderer();
  const benchmarkCount = useMemo(
    () => benchmarkCountFromQuery(typeof window === "undefined" ? "" : window.location.search),
    [],
  );
  const [qualityTier, setQualityTier] = useState<QualityTier>(
    () => qualityFromQuery(typeof window === "undefined" ? "" : window.location.search) ?? "high",
  );

  const benchmark = useMemo(
    () => (benchmarkCount ? createBenchmarkSnapshot(benchmarkCount) : null),
    [benchmarkCount],
  );

  // ?demo=1 uses the rich bundled Metropolis fixture so recordings show the
  // look; live scanned cities continue to stream over the websocket.
  const snapshot =
    benchmark ??
    (demo
      ? DEMO_CITY_SNAPSHOT
      : {
          name: city.cityName,
          cityId: city.cityId,
          grid: city.grid,
          districts: city.districts,
          buildings: city.buildings,
        });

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
            tests={city.tests}
            onPick={(buildingId) => {
              store.requestDiff(buildingId);
            }}
            onQualityChange={setQualityTier}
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
