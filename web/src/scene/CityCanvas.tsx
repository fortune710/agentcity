import type { RendererBackend } from "./renderer/types";
import { WebGPUCanvas } from "./WebGPUCanvas";
import type { CitySnapshotInput } from "./webgl2/sceneModel";
import type { BuildingTestState, WebGL2SceneProps } from "./webgl2/WebGL2Scene";
import { WebGL2Scene } from "./webgl2/WebGL2Scene";

export interface CityCanvasProps {
  renderer: RendererBackend;
  snapshot: CitySnapshotInput;
  tests?: Record<string, BuildingTestState>;
  onPick?: WebGL2SceneProps["onPick"];
  onQualityChange?: WebGL2SceneProps["onQualityChange"];
}

/** Top-level canvas selector: WebGPU when available, otherwise WebGL 2.0. */
export function CityCanvas({
  renderer,
  snapshot,
  tests,
  onPick,
  onQualityChange,
}: CityCanvasProps) {
  if (renderer === "webgl2") {
    return (
      <WebGL2Scene
        snapshot={snapshot}
        tests={tests}
        onPick={onPick}
        onQualityChange={onQualityChange}
      />
    );
  }
  return (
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
  );
}
