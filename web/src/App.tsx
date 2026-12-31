import { useEffect, useMemo, useState } from "react";
import { rendererFromQuery } from "./scene/renderer/types";
import { WebGL2Scene } from "./scene/webgl2/WebGL2Scene";
import { WebGPUCanvas } from "./scene/WebGPUCanvas";
import { createWsStore, type WsState } from "./state/wsStore";
import { DemoMode } from "./ui/DemoMode";
import { DiffDrawer } from "./ui/DiffDrawer";
import { isDemoQuery } from "./ui/demoQuery";
import { Hud } from "./ui/Hud";

function wsUrl(): string {
  const proto = window.location.protocol === "https:" ? "wss" : "ws";
  return `${proto}://${window.location.host}/ws`;
}

export function App() {
  const demo = useMemo(() => isDemoQuery(), []);
  const renderer = useMemo(() => rendererFromQuery(window.location.search), []);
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

  const snapshot = {
    name: city.cityName,
    cityId: city.cityId,
    grid: city.grid,
    districts: city.districts,
    buildings: city.buildings,
  };

  return (
    <main className={`app app-scene${demo ? " app-demo" : ""}`}>
      {!demo && (
        <header className="brand">
          <h1>AgentCity</h1>
          <p>Miniature Metropolis — {renderer === "webgl2" ? "WebGL 2.0" : "WebGPU"}</p>
        </header>
      )}
      {demo && <h1 className="sr-only">AgentCity</h1>}
      <Hud
        cityName={city.cityName || "AgentCity"}
        buildingCount={city.buildings.length}
        renderer={renderer}
        demo={demo}
      />
      <DemoMode enabled={demo} />
      <div className="viewport" aria-label="city viewport" data-demo={demo ? "1" : "0"}>
        {renderer === "webgl2" ? (
          <WebGL2Scene
            snapshot={snapshot}
            tests={city.tests}
            onPick={(buildingId) => {
              store.requestDiff(buildingId);
            }}
          />
        ) : (
          <WebGPUCanvas>
            <mesh position={[0, 1, 0]} castShadow>
              <boxGeometry args={[2, 2, 2]} />
              <meshStandardMaterial color="#d9ecec" />
            </mesh>
            <mesh rotation={[-Math.PI / 2, 0, 0]} receiveShadow>
              <planeGeometry args={[200, 200]} />
              <meshStandardMaterial color="#6b8f71" />
            </mesh>
          </WebGPUCanvas>
        )}
      </div>
      <DiffDrawer
        open={city.diff !== null}
        buildingId={city.diff?.buildingId ?? ""}
        path={city.diff?.path ?? ""}
        mode={city.diff?.diff ? "git" : "preview"}
        preview={city.diff?.preview}
        hunks={
          city.diff?.diff ? [{ header: "diff", lines: city.diff.diff.split("\n") }] : undefined
        }
        onClose={() => {
          store.clearDiff();
        }}
      />
    </main>
  );
}
