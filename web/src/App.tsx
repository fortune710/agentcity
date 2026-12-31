import { useEffect, useMemo, useState } from "react";
import { CityCanvas } from "./scene/CityCanvas";
import { detectRendererBackend } from "./scene/renderer/detect";
import type { RendererBackend } from "./scene/renderer/types";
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

  const snapshot = {
    name: city.cityName,
    cityId: city.cityId,
    grid: city.grid,
    districts: city.districts,
    buildings: city.buildings,
  };

  return (
    <main className={`app app-scene${demo ? " app-demo" : ""}`}>
      <AppHeader demo={demo} renderer={renderer} />
      {renderer ? (
        <Hud
          cityName={city.cityName || "AgentCity"}
          buildingCount={city.buildings.length}
          renderer={renderer}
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
