import { WebGPUCanvas } from "./scene/WebGPUCanvas";

export function App() {
  return (
    <main className="app app-scene">
      <header className="brand">
        <h1>AgentCity</h1>
        <p>Miniature Metropolis — WebGPU kit scaffold</p>
      </header>
      <div className="viewport" aria-label="city viewport">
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
