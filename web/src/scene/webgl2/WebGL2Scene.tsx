import { Canvas, useFrame, useThree, type ThreeEvent } from "@react-three/fiber";
import { useEffect, useLayoutEffect, useMemo, useRef, useState } from "react";
import { BoxGeometry, InstancedBufferAttribute, Matrix4, type InstancedMesh } from "three";
import { buildingIdFromInstance } from "../picking";
import { shouldUseDistrictLOD } from "../districtLOD";
import { resolveTestVisual, type TestVisual } from "../testEffects";
import { logSceneInitialized } from "../../state/clientLogger";
import { createFacadeMaterial, hexToRgb } from "./facadeMaterial";
import { buildCitySceneModel, type CitySnapshotInput, type SceneBuilding } from "./sceneModel";
import { createTrafficUpdater } from "./trafficUpdater";

const dummy = new Matrix4();

export interface BuildingTestState {
  status: "pass" | "fail" | "unknown";
  previous: "pass" | "fail" | "unknown" | null;
  staleSinceEdit: boolean;
}

export interface WebGL2SceneProps {
  snapshot: CitySnapshotInput;
  tests?: Record<string, BuildingTestState>;
  onPick?: (buildingId: string) => void;
}

export function WebGL2Scene({ snapshot, tests, onPick }: WebGL2SceneProps) {
  const started = useRef(performance.now());
  const model = useMemo(() => buildCitySceneModel(snapshot), [snapshot]);

  useEffect(() => {
    if (!snapshot.cityId && model.buildings.length === 0) return;
    void logSceneInitialized({
      renderer: "webgl2",
      city_id: model.cityId,
      building_count: model.buildings.length,
      duration_ms: Math.round(performance.now() - started.current),
    });
  }, [model, snapshot.cityId]);

  return (
    <Canvas
      orthographic
      camera={{ position: [58, 52, 58], zoom: 14, near: 0.1, far: 2000 }}
      gl={{ antialias: true, powerPreference: "high-performance" }}
      shadows
      style={{ width: "100%", height: "100%", background: "#8eb6c9" }}
      data-testid="webgl2-canvas"
      onCreated={({ camera }) => {
        camera.lookAt(24, 0, 8);
      }}
    >
      <color attach="background" args={["#8eb6c9"]} />
      <ambientLight intensity={0.4} />
      <directionalLight position={[40, 80, 20]} intensity={1.15} castShadow />
      <hemisphereLight args={["#dcecf8", "#4a6d7c", 0.35]} />
      <mesh rotation={[-Math.PI / 2, 0, 0]} receiveShadow position={[24, -0.05, 10]}>
        <planeGeometry args={[220, 220]} />
        <meshStandardMaterial color="#6b8f71" />
      </mesh>
      <CityMeshes model={model} tests={tests ?? {}} onPick={onPick} />
    </Canvas>
  );
}

function CityMeshes({
  model,
  tests,
  onPick,
}: {
  model: ReturnType<typeof buildCitySceneModel>;
  tests: Record<string, BuildingTestState>;
  onPick?: (buildingId: string) => void;
}) {
  const camera = useThree((s) => s.camera);
  const [lod, setLod] = useState(false);
  useFrame(() => {
    const dist = camera.position.length();
    const next = shouldUseDistrictLOD(dist);
    if (next !== lod) setLod(next);
  });

  return (
    <group>
      <Roads model={model} />
      <Water model={model} />
      <Lots model={model} />
      {lod ? (
        <DistrictMassing model={model} />
      ) : (
        <Buildings model={model} tests={tests} onPick={onPick} />
      )}
      <Traffic model={model} />
    </group>
  );
}

function Buildings({
  model,
  tests,
  onPick,
}: {
  model: ReturnType<typeof buildCitySceneModel>;
  tests: Record<string, BuildingTestState>;
  onPick?: (buildingId: string) => void;
}) {
  const meshRef = useRef<InstancedMesh>(null);
  const material = useMemo(() => createFacadeMaterial(), []);
  const geometry = useMemo(() => new BoxGeometry(1, 1, 1), []);
  const ids = useMemo(() => model.buildings.map((b) => b.id), [model.buildings]);

  useLayoutEffect(() => {
    const mesh = meshRef.current;
    if (!mesh || typeof mesh.setMatrixAt !== "function") return;
    const tint = new Float32Array(model.buildings.length * 3);
    const accent = new Float32Array(model.buildings.length * 3);
    const floors = new Float32Array(model.buildings.length);
    const rhythm = new Float32Array(model.buildings.length);
    model.buildings.forEach((b, i) => {
      dummy.makeScale(b.w, b.height, b.d);
      dummy.setPosition(b.x + b.w / 2, b.height / 2, b.z + b.d / 2);
      mesh.setMatrixAt(i, dummy);
      const rgb = hexToRgb(b.facade.tint);
      const acc = hexToRgb(b.facade.accent);
      tint.set(rgb, i * 3);
      accent.set(acc, i * 3);
      floors[i] = b.facade.floors;
      rhythm[i] = b.facade.windowRhythm;
    });
    mesh.instanceMatrix.needsUpdate = true;
    geometry.setAttribute("instanceTint", new InstancedBufferAttribute(tint, 3));
    geometry.setAttribute("instanceAccent", new InstancedBufferAttribute(accent, 3));
    geometry.setAttribute("instanceFloors", new InstancedBufferAttribute(floors, 1));
    geometry.setAttribute("instanceRhythm", new InstancedBufferAttribute(rhythm, 1));
  }, [geometry, model.buildings]);

  useEffect(() => {
    return () => {
      material.dispose();
      geometry.dispose();
    };
  }, [geometry, material]);

  return (
    <group>
      <instancedMesh
        ref={meshRef}
        args={[geometry, material, Math.max(model.buildings.length, 1)]}
        castShadow
        receiveShadow
        onClick={(ev: ThreeEvent<MouseEvent>) => {
          const id = buildingIdFromInstance(ev.instanceId, ids);
          if (id) onPick?.(id);
        }}
      />
      {model.buildings.map((b) => (
        <TestMarker key={b.id} building={b} visual={visualFor(b.id, tests)} />
      ))}
    </group>
  );
}

function visualFor(id: string, tests: Record<string, BuildingTestState>): TestVisual {
  const state = tests[id];
  if (!state) return "none";
  return resolveTestVisual(state.status, state.previous, state.staleSinceEdit);
}

function TestMarker({ building, visual }: { building: SceneBuilding; visual: TestVisual }) {
  if (visual === "none") return null;
  const color = markerColor(visual);
  return (
    <mesh
      position={[building.x + building.w / 2, building.height + 1.1, building.z + building.d / 2]}
    >
      <sphereGeometry args={[0.45, 10, 10]} />
      <meshStandardMaterial color={color} emissive={color} emissiveIntensity={0.4} />
    </mesh>
  );
}

function markerColor(visual: TestVisual): string {
  switch (visual) {
    case "fire":
      return "#ef4444";
    case "extinguish":
      return "#38bdf8";
    case "craneFlag":
      return "#22c55e";
    case "smolder":
      return "#78716c";
    case "fadedFlag":
      return "#86efac";
    case "none":
      return "#ffffff";
  }
}

function DistrictMassing({ model }: { model: ReturnType<typeof buildCitySceneModel> }) {
  return (
    <group>
      {model.massing.map((m) => {
        const district = model.districts.find((d) => d.id === m.districtId);
        if (!district) return null;
        return (
          <mesh
            key={m.districtId}
            position={[district.x + district.w / 2, m.height / 2, district.z + district.d / 2]}
            castShadow
          >
            <boxGeometry args={[district.w * 0.7, m.height, district.d * 0.7]} />
            <meshStandardMaterial color={m.color} />
          </mesh>
        );
      })}
    </group>
  );
}

function Roads({ model }: { model: ReturnType<typeof buildCitySceneModel> }) {
  const nodes = useMemo(() => new Map(model.roads.nodes.map((n) => [n.id, n.pos])), [model.roads]);
  return (
    <group>
      {model.roads.edges.map((edge) => {
        const a = nodes.get(edge.from);
        const b = nodes.get(edge.to);
        if (!a || !b) return null;
        const dx = b.x - a.x;
        const dz = b.z - a.z;
        const len = Math.hypot(dx, dz);
        const yaw = Math.atan2(dx, dz);
        return (
          <mesh
            key={edge.id}
            position={[(a.x + b.x) / 2, 0.04, (a.z + b.z) / 2]}
            rotation={[0, yaw, 0]}
            receiveShadow
          >
            <boxGeometry args={[1.6, 0.08, Math.max(len, 0.2)]} />
            <meshStandardMaterial color="#4b5563" />
          </mesh>
        );
      })}
    </group>
  );
}

function Water({ model }: { model: ReturnType<typeof buildCitySceneModel> }) {
  return (
    <group>
      {model.water.map((plane) => (
        <mesh
          key={`${String(plane.x)}:${String(plane.z)}:${String(plane.w)}`}
          rotation={[-Math.PI / 2, 0, 0]}
          position={[plane.x + plane.w / 2, 0.02, plane.z + plane.d / 2]}
        >
          <planeGeometry args={[plane.w, plane.d]} />
          <meshStandardMaterial color="#3b82a0" transparent opacity={0.85} />
        </mesh>
      ))}
    </group>
  );
}

function Lots({ model }: { model: ReturnType<typeof buildCitySceneModel> }) {
  return (
    <group>
      {model.lots.map((lot) => (
        <LotMesh key={`${String(lot.x)}:${String(lot.z)}`} x={lot.x} z={lot.z} kind={lot.kind} />
      ))}
    </group>
  );
}

function LotMesh({ x, z, kind }: { x: number; z: number; kind: string }) {
  if (kind === "cleared") {
    return (
      <mesh rotation={[-Math.PI / 2, 0, 0]} position={[x + 1.5, 0.03, z + 1.5]}>
        <planeGeometry args={[3, 3]} />
        <meshStandardMaterial color="#c4b59a" />
      </mesh>
    );
  }
  const park = kind === "plaza" ? "#d6d3d1" : "#3f7d4e";
  return (
    <group position={[x + 1.5, 0, z + 1.5]}>
      <mesh rotation={[-Math.PI / 2, 0, 0]} position={[0, 0.03, 0]}>
        <planeGeometry args={[3.2, 3.2]} />
        <meshStandardMaterial color={park} />
      </mesh>
      {kind === "trees" || kind === "park" ? (
        <mesh position={[0, 1.1, 0]} castShadow>
          <coneGeometry args={[0.7, 2.2, 8]} />
          <meshStandardMaterial color="#166534" />
        </mesh>
      ) : null}
    </group>
  );
}

function Traffic({ model }: { model: ReturnType<typeof buildCitySceneModel> }) {
  const meshRef = useRef<InstancedMesh>(null);
  const updater = useMemo(
    () => createTrafficUpdater(model.roads, model.traffic),
    [model.roads, model.traffic],
  );
  useFrame((_, dt) => {
    updater.step(dt);
    const mesh = meshRef.current;
    if (!mesh || typeof mesh.setMatrixAt !== "function") return;
    for (let i = 0; i < updater.cars.length; i++) {
      dummy.fromArray(updater.matrices, i * 16);
      mesh.setMatrixAt(i, dummy);
    }
    mesh.instanceMatrix.needsUpdate = true;
  });
  if (!updater.cars.length) return null;
  return (
    <instancedMesh ref={meshRef} args={[undefined, undefined, updater.cars.length]} castShadow>
      <boxGeometry args={[1, 1, 1]} />
      <meshStandardMaterial color="#f59e0b" />
    </instancedMesh>
  );
}
