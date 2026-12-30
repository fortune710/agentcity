import { useMemo } from "react";
import { WebGPUCanvas } from "./scene/WebGPUCanvas";
import { DemoMode } from "./ui/DemoMode";
import { isDemoQuery } from "./ui/demoQuery";
import { Hud } from "./ui/Hud";

export function App() {
  const demo = useMemo(() => isDemoQuery(), []);

  return (
    <main className={`app app-scene${demo ? " app-demo" : ""}`}>
      {!demo && (
        <header className="brand">
          <h1>AgentCity</h1>
          <p>Miniature Metropolis — WebGPU kit scaffold</p>
        </header>
      )}
      {demo && <h1 className="sr-only">AgentCity</h1>}
      <Hud cityName="AgentCity" buildingCount={0} renderer="webgpu" demo={demo} />
      <DemoMode enabled={demo} />
      <div className="viewport" aria-label="city viewport" data-demo={demo ? "1" : "0"}>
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
      </div>
    </main>
  );
}
