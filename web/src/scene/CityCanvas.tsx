import type { Construction } from "../state/buildingAnimationController";
import type { RendererBackend } from "./renderer/types";
import type { CitySnapshotInput } from "./webgl2/sceneModel";
import type { BuildingTestState, WebGL2SceneProps } from "./webgl2/WebGL2Scene";
import { WebGL2Scene } from "./webgl2/WebGL2Scene";

export interface CityCanvasProps {
  renderer: RendererBackend;
  snapshot: CitySnapshotInput;
  tests?: Record<string, BuildingTestState>;
  construction?: Construction;
  onPick?: WebGL2SceneProps["onPick"];
  onQualityChange?: WebGL2SceneProps["onQualityChange"];
  settings?: WebGL2SceneProps["settings"];
  settingsReady?: boolean;
  presence?: WebGL2SceneProps["presence"];
}

/**
 * Top-level canvas selector. Both WebGPU and WebGL 2.0 host the shared
 * Miniature Metropolis scene graph (modular kit + scenery) so visuals stay
 * in parity until dedicated WGSL facade materials land.
 */
export function CityCanvas({
  renderer: _renderer,
  snapshot,
  tests,
  construction,
  onPick,
  onQualityChange,
  settings,
  settingsReady,
  presence,
}: CityCanvasProps) {
  return (
    <WebGL2Scene
      snapshot={snapshot}
      tests={tests}
      construction={construction}
      onPick={onPick}
      onQualityChange={onQualityChange}
      settings={settings}
      settingsReady={settingsReady}
      presence={presence}
    />
  );
}
