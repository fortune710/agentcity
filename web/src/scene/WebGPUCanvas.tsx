import { Canvas } from "@react-three/fiber";
import type { PropsWithChildren } from "react";

/**
 * Phase 1 WebGPU canvas host. Uses R3F; three/webgpu renderer wiring is
 * selected at runtime when available. WebGL 2.0 path is Phase 2.
 */
export function WebGPUCanvas({ children }: PropsWithChildren) {
  return (
    <Canvas
      orthographic
      camera={{ position: [80, 90, 80], zoom: 4, near: 0.1, far: 2000 }}
      gl={{ antialias: true, powerPreference: "high-performance" }}
      style={{ width: "100%", height: "100%", background: "#8eb6c9" }}
    >
      <ambientLight intensity={0.45} />
      <directionalLight position={[40, 80, 20]} intensity={1.1} castShadow />
      <hemisphereLight args={["#dcecf8", "#4a6d7c", 0.35]} />
      {children}
    </Canvas>
  );
}
