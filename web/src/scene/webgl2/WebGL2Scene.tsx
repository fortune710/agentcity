import { Canvas, useFrame, useThree, type ThreeEvent } from "@react-three/fiber";
import {
  useCallback,
  useEffect,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
  type RefObject,
} from "react";
import {
  BoxGeometry,
  ConeGeometry,
  InstancedBufferAttribute,
  Matrix4,
  MeshStandardMaterial,
  PlaneGeometry,
  type InstancedMesh,
  type OrthographicCamera,
} from "three";
import { buildingIdFromInstance } from "../picking";
import { DISTRICT_LOD_DISTANCE } from "../districtLOD";
import { resolveTestVisual, type TestVisual } from "../testEffects";
import {
  logEffectsInitialized,
  logSceneInitialized,
  logShaderError,
  logWeather,
} from "../../state/clientLogger";
import type { Construction } from "../../state/buildingAnimationController";
import type { Move, Teammate } from "../../state/presenceStore";
import { DEFAULT_SETTINGS, effectsFor, type VisualSettings } from "../../state/visualSettings";
import { useWeather, type WeatherChange } from "../../state/weather";
import {
  ALL_PART_KINDS,
  groupPartsByKind,
  type BuildingPartInstance,
  type PartKind,
} from "../buildingParts";
import { hexToRgb } from "./facadeMaterial";
import {
  createFallbackBuildingResources,
  createKitPartResources,
  disposeKitPartResources,
  kitPartPickIds,
} from "./kitSceneResources";
import { totalParticleCap } from "./particlePools";
import { buildCitySceneModel, type CitySnapshotInput, type SceneBuilding } from "./sceneModel";
import { fillTestMarkerMatrices } from "./testMarkers";
import { createTrafficUpdater } from "./trafficUpdater";
import {
  ContactShadows,
  ShaderWater,
  TestParticles,
  TiltShiftRig,
  WeatherParticles,
} from "./WebGL2Effects";
import { createAdaptiveQuality } from "./adaptiveQuality";
import { atmosphereFor, type Atmosphere } from "./atmosphere";
import { AtmosphereRig } from "./AtmosphereRig";
import { growthScales, scaleParts } from "./construction";
import { Rigs } from "./Rigs";
import { Trucks } from "./Trucks";
import { PointerReporter, Teammates } from "./Teammates";
import { sampleBenchmark } from "./benchmarkFixture";
import {
  benchmarkCountFromQuery,
  cameraFraming,
  clampDpr,
  framingDistance,
  qualityFromQuery,
  settingsForTier,
  shouldUseCityDistrictLOD,
  simulateFpsFromQuery,
  type CityExtent,
  type QualityTier,
} from "./perfBudget";
import {
  cityExtent,
  cityViewFromCamera,
  fillBuildingMatrices,
  fillKitPartMatrices,
  fillLotMatrices,
  fillMassingMatrices,
  fillRoadMatrices,
  fillSidewalkMatrices,
  fillTreeMatrices,
  fillWaterMatrices,
  shouldSkipBuildingMatrixFill,
} from "./instanceFill";
import { readPerfDrawCalls } from "./sceneDrawCalls";
import { resolveVisualTests, type BuildingTestState } from "./visualTests";

export type { BuildingTestState };

/** Above this count, collapse to one box InstancedMesh (benchmark / huge repos). */
const KIT_INSTANCE_LIMIT = 180;

export interface WebGL2SceneProps {
  snapshot: CitySnapshotInput;
  tests?: Record<string, BuildingTestState>;
  construction?: Construction;
  onPick?: (buildingId: string) => void;
  onQualityChange?: (tier: QualityTier) => void;
  settings?: VisualSettings;
  /** False while config-file defaults are still loading, so they apply without a fade. */
  settingsReady?: boolean;
  /** Teammates to draw, and where to say this user is pointing. */
  presence?: { teammates: readonly Teammate[]; onMove?: (to: Move) => void };
}

export interface AgentCityPerfStats {
  fps_avg: number;
  draw_calls: number;
  quality_tier: QualityTier;
  shadow_map_size: number;
  building_count: number;
  visible_buildings: number;
}

declare global {
  interface Window {
    __AGENTCITY_PERF__?: AgentCityPerfStats;
  }
}

function readSearch(): string {
  return typeof window === "undefined" ? "" : window.location.search;
}

export function WebGL2Scene({
  snapshot,
  tests,
  construction,
  onPick,
  onQualityChange,
  settings: visual = DEFAULT_SETTINGS,
  settingsReady = true,
  presence,
}: WebGL2SceneProps) {
  const started = useRef(performance.now());
  const model = useMemo(() => buildCitySceneModel(snapshot), [snapshot]);
  const override = qualityFromQuery(readSearch());
  const [tier, setTier] = useState<QualityTier>(override ?? "high");
  const settings = settingsForTier(tier);
  const dpr = clampDpr(
    typeof window === "undefined" ? 1 : window.devicePixelRatio,
    settings.dprMax,
  );
  const extent = useMemo(() => cityExtent(model), [model]);
  const framing = useMemo(
    () => cameraFraming(extent, model.buildings.length),
    [extent, model.buildings.length],
  );

  const { timeOfDay } = visual;
  const onWeather = useCallback<WeatherChange>(
    (state, mode, nextChangeMs) => {
      void logWeather({
        renderer: "webgl2",
        city_id: model.cityId,
        weather: state,
        time_of_day: timeOfDay,
        mode,
        next_change_ms: nextChangeMs,
      });
    },
    [model.cityId, timeOfDay],
  );
  const weather = useWeather(visual.weather, onWeather, settingsReady);
  const look = useRef(atmosphereFor("clear", "daylight"));
  const { reducedEffects, precipitation } = effectsFor(visual.reducedEffects, tier);
  const visualTests = useMemo(() => resolveVisualTests(model.cityId, tests), [model.cityId, tests]);

  useEffect(() => {
    if (!snapshot.cityId && model.buildings.length === 0) return;
    void logSceneInitialized({
      renderer: "webgl2",
      city_id: model.cityId,
      building_count: model.buildings.length,
      duration_ms: Math.round(performance.now() - started.current),
    });
    void logEffectsInitialized({
      renderer: "webgl2",
      particle_cap: totalParticleCap(reducedEffects),
      reduced_effects: reducedEffects,
      tilt_shift: !reducedEffects,
      contact_shadows: !reducedEffects,
      soft_shadows: settings.shadows,
      water: true,
      particles: true,
    });
  }, [model, reducedEffects, settings.shadows, snapshot.cityId]);

  useEffect(() => {
    onQualityChange?.(tier);
  }, [onQualityChange, tier]);

  return (
    <Canvas
      orthographic
      dpr={dpr}
      camera={{
        position: framing.position,
        zoom: framing.zoom,
        near: 0.1,
        far: 4000,
      }}
      gl={{ antialias: settings.antialias, powerPreference: "high-performance" }}
      shadows={settings.shadows}
      style={{ width: "100%", height: "100%", background: "#8eb6c9" }}
      data-testid="webgl2-canvas"
      onCreated={({ gl }) => {
        gl.shadowMap.enabled = settings.shadows;
        gl.debug.onShaderError = (ctx, _program, vs, fs) => {
          const vsLog = ctx.getShaderInfoLog(vs) ?? "";
          const fsLog = ctx.getShaderInfoLog(fs) ?? "";
          void logShaderError({
            renderer: "webgl2",
            shader: "webgl2",
            message: `${vsLog} ${fsLog}`.trim() || "shader compile failed",
          });
        };
      }}
    >
      <CameraRig framing={framing} />
      <AtmosphereRig
        weather={weather}
        timeOfDay={timeOfDay}
        settled={settingsReady}
        look={look}
        model={model}
        reducedEffects={reducedEffects}
        shadowMapSize={settings.shadowMapSize}
      />
      <GroundPlane extent={extent} />
      <CityMeshes
        model={model}
        tests={visualTests}
        construction={construction}
        look={look}
        reducedEffects={reducedEffects}
        precipitation={precipitation}
        onPick={onPick}
        tier={tier}
        onTier={setTier}
        extent={extent}
        fittedDistance={framingDistance(framing.camDist)}
      />
      {presence ? <Teammates model={model} teammates={presence.teammates} /> : null}
      {presence?.onMove ? <PointerReporter onMove={presence.onMove} /> : null}
      <TiltShiftRig reducedEffects={reducedEffects} />
    </Canvas>
  );
}

function CameraRig({ framing }: { framing: ReturnType<typeof cameraFraming> }) {
  const camera = useThree((s) => s.camera);
  useLayoutEffect(() => {
    camera.position.set(framing.position[0], framing.position[1], framing.position[2]);
    if ("isOrthographicCamera" in camera && camera.isOrthographicCamera) {
      (camera as OrthographicCamera).zoom = framing.zoom;
    }
    camera.lookAt(framing.lookAt[0], framing.lookAt[1], framing.lookAt[2]);
    camera.updateProjectionMatrix();
  }, [camera, framing]);
  return null;
}

function CityMeshes({
  model,
  tests,
  construction,
  look,
  reducedEffects,
  precipitation,
  onPick,
  tier,
  onTier,
  extent,
  fittedDistance,
}: {
  model: ReturnType<typeof buildCitySceneModel>;
  tests: Record<string, BuildingTestState>;
  construction?: Construction;
  look: RefObject<Atmosphere>;
  reducedEffects: boolean;
  precipitation: boolean;
  onPick?: (buildingId: string) => void;
  tier: QualityTier;
  onTier: (tier: QualityTier) => void;
  extent: CityExtent;
  fittedDistance: number;
}) {
  const camera = useThree((s) => s.camera);
  const gl = useThree((s) => s.gl);
  const [lod, setLod] = useState(false);
  const quality = useMemo(
    () =>
      createAdaptiveQuality({
        initial: qualityFromQuery(readSearch()) ?? "high",
        override: qualityFromQuery(readSearch()),
        cityId: model.cityId,
      }),
    [model.cityId],
  );
  const simulateFps = simulateFpsFromQuery(readSearch());
  const keepBuildings = benchmarkCountFromQuery(readSearch()) !== null;
  const fpsEma = useRef(simulateFps ?? 60);
  const benchStarted = useRef(performance.now());
  const benchLogged = useRef(false);
  const visibleBuildings = useRef(model.buildings.length);
  const onVisible = useCallback((count: number) => {
    visibleBuildings.current = count;
  }, []);

  useFrame((_, dt) => {
    const dist = Math.hypot(
      camera.position.x - extent.cx,
      camera.position.y - 0,
      camera.position.z - extent.cz,
    );
    const nextLod = keepBuildings
      ? false
      : shouldUseCityDistrictLOD(dist, fittedDistance, DISTRICT_LOD_DISTANCE);
    if (nextLod !== lod) setLod(nextLod);

    const instant = simulateFps ?? (dt > 0 ? 1 / dt : 60);
    fpsEma.current = fpsEma.current * 0.9 + instant * 0.1;
    const drawCalls = readPerfDrawCalls({
      tiltShiftEnabled: !reducedEffects,
      fallback: gl.info.render.calls,
    });
    const now = performance.now();
    void quality.sampleAndLog(fpsEma.current, now, {
      drawCalls,
      fpsAvg: Math.round(fpsEma.current * 10) / 10,
    });
    const nextTier = quality.getTier();
    if (nextTier !== tier) onTier(nextTier);

    const settings = quality.getSettings();
    if (typeof window !== "undefined") {
      window.__AGENTCITY_PERF__ = {
        fps_avg: Math.round(fpsEma.current * 10) / 10,
        draw_calls: drawCalls,
        quality_tier: nextTier,
        shadow_map_size: settings.shadowMapSize,
        building_count: model.buildings.length,
        visible_buildings: lod ? 0 : visibleBuildings.current,
      };
    }

    if (!benchLogged.current && now - benchStarted.current >= 2000) {
      benchLogged.current = true;
      const sample = sampleBenchmark({
        fpsAvg: Math.round(fpsEma.current * 10) / 10,
        drawCalls,
        shadowMapSize: settings.shadowMapSize,
        qualityTier: nextTier,
        durationMs: Math.round(now - benchStarted.current),
        cityId: model.cityId,
      });
      void sample.log();
    }
  });

  return (
    <group>
      <Roads model={model} />
      <Sidewalks model={model} />
      {reducedEffects ? <Water model={model} /> : <ShaderWater model={model} />}
      {!reducedEffects ? <ContactShadows buildings={model.buildings} /> : null}
      <Lots model={model} />
      {precipitation ? (
        <WeatherParticles model={model} look={look} reducedEffects={reducedEffects} />
      ) : null}
      <TestParticles model={model} tests={tests} reducedEffects={reducedEffects} />
      {lod ? (
        <DistrictMassing model={model} />
      ) : (
        <Buildings
          model={model}
          tests={tests}
          growth={construction?.growth}
          onPick={onPick}
          keepAll={keepBuildings}
          onVisible={onVisible}
        />
      )}
      {construction ? (
        <Rigs
          buildings={model.buildings}
          levels={construction.cranes}
          sessions={construction.sessions}
          lamps={construction.lamps}
          steadyLamp={reducedEffects}
        />
      ) : null}
      {construction ? (
        <Trucks model={model} trucks={construction.trucks} steadyBeacon={reducedEffects} />
      ) : null}
      <Traffic model={model} />
    </group>
  );
}

function GroundPlane({ extent }: { extent: CityExtent }) {
  const material = useMemo(() => {
    const mat = new MeshStandardMaterial({ color: "#7a9a72", roughness: 0.92, metalness: 0.02 });
    return mat;
  }, []);
  useEffect(() => {
    return () => {
      material.dispose();
    };
  }, [material]);
  const size = Math.max(160, extent.span * 2.2);
  return (
    <group>
      <mesh rotation={[-Math.PI / 2, 0, 0]} receiveShadow position={[extent.cx, -0.06, extent.cz]}>
        <planeGeometry args={[size, size, 24, 24]} />
        <primitive object={material} attach="material" />
      </mesh>
      {/* Subtle lawn patches for ground variation without a heavy texture atlas */}
      <mesh rotation={[-Math.PI / 2, 0, 0]} position={[extent.cx + size * 0.12, -0.04, extent.cz]}>
        <planeGeometry args={[size * 0.35, size * 0.55]} />
        <meshStandardMaterial color="#6f9468" roughness={1} />
      </mesh>
      <mesh
        rotation={[-Math.PI / 2, 0, 0]}
        position={[extent.cx - size * 0.18, -0.045, extent.cz + size * 0.1]}
      >
        <planeGeometry args={[size * 0.28, size * 0.4]} />
        <meshStandardMaterial color="#879e70" roughness={1} />
      </mesh>
    </group>
  );
}

function Buildings({
  model,
  tests,
  growth,
  onPick,
  keepAll,
  onVisible,
}: {
  model: ReturnType<typeof buildCitySceneModel>;
  tests: Record<string, BuildingTestState>;
  growth?: Construction["growth"];
  onPick?: (buildingId: string) => void;
  keepAll: boolean;
  onVisible: (count: number) => void;
}) {
  const useKit = model.buildings.length <= KIT_INSTANCE_LIMIT;
  const baseGroups = useMemo(
    () => (useKit ? groupPartsByKind(model.buildings) : null),
    [model.buildings, useKit],
  );
  const scales = useMemo(() => growthScales(model.buildings, growth ?? {}), [model, growth]);
  const growing = Object.keys(scales).length > 0;
  const buildings = useMemo(
    () =>
      growing
        ? model.buildings.map((b) => ({ ...b, height: b.height * (scales[b.id] ?? 1) }))
        : model.buildings,
    [growing, model.buildings, scales],
  );
  const meshRef = useRef<InstancedMesh>(null);
  const fallback = useMemo(() => createFallbackBuildingResources(useKit), [useKit]);
  const material = fallback?.material ?? null;
  const geometry = fallback?.geometry ?? null;
  const ids = useMemo(() => model.buildings.map((b) => b.id), [model.buildings]);
  const camera = useThree((s) => s.camera);
  const filledBuildings = useRef<SceneBuilding[] | null>(null);
  const filledCamera = useRef({ x: Number.NaN, z: Number.NaN });
  const filledOnce = useRef(false);

  useLayoutEffect(() => {
    if (useKit) {
      onVisible(model.buildings.length);
      return;
    }
    const mesh = meshRef.current;
    if (!mesh || !geometry || typeof mesh.setMatrixAt !== "function") return;
    const visible = fillBuildingMatrices(mesh, buildings, null);
    onVisible(visible);
    writeFacadeAttributes(geometry, buildings);
    filledBuildings.current = buildings;
    filledOnce.current = true;
  }, [buildings, geometry, model.buildings.length, onVisible, useKit]);

  useFrame(() => {
    if (useKit) return;
    const mesh = meshRef.current;
    if (!mesh || typeof mesh.setMatrixAt !== "function") return;
    const cameraUnchanged =
      filledCamera.current.x === camera.position.x && filledCamera.current.z === camera.position.z;
    if (
      shouldSkipBuildingMatrixFill({
        keepAll,
        buildingsUnchanged: filledBuildings.current === buildings,
        cameraUnchanged,
        alreadyFilled: filledOnce.current,
      })
    ) {
      return;
    }
    const radius = Math.max(80, camera.position.length() * 1.4);
    const visible = fillBuildingMatrices(
      mesh,
      buildings,
      keepAll ? null : cityViewFromCamera(camera.position.x, camera.position.z, radius),
    );
    onVisible(visible);
    filledBuildings.current = buildings;
    filledCamera.current = { x: camera.position.x, z: camera.position.z };
    filledOnce.current = true;
  });

  useEffect(() => {
    return () => {
      material?.dispose();
      geometry?.dispose();
    };
  }, [geometry, material]);

  const markerBuildings = useMemo(
    () => model.buildings.filter((b) => visualFor(b.id, tests) !== "none"),
    [model.buildings, tests],
  );

  if (!useKit && geometry && material) {
    return (
      <group>
        <instancedMesh
          ref={meshRef}
          args={[geometry, material, Math.max(model.buildings.length, 1)]}
          castShadow
          receiveShadow
          frustumCulled
          onClick={(ev: ThreeEvent<MouseEvent>) => {
            const id = buildingIdFromInstance(ev.instanceId, ids);
            if (id) onPick?.(id);
          }}
        />
        <TestMarkers buildings={markerBuildings} tests={tests} />
      </group>
    );
  }

  return (
    <group>
      {ALL_PART_KINDS.map((kind) => {
        const parts = scaleParts(baseGroups?.[kind] ?? [], scales);
        if (!parts.length) return null;
        return (
          <KitPartMesh
            key={kind}
            kind={kind}
            parts={parts}
            pickIds={kitPartPickIds(kind, parts)}
            onPick={onPick}
          />
        );
      })}
      <TestMarkers buildings={markerBuildings} tests={tests} />
    </group>
  );
}

function writeFacadeAttributes(geometry: BoxGeometry, buildings: SceneBuilding[]): void {
  const tint = new Float32Array(buildings.length * 3);
  const accent = new Float32Array(buildings.length * 3);
  const floors = new Float32Array(buildings.length);
  const rhythm = new Float32Array(buildings.length);
  buildings.forEach((b, i) => {
    tint.set(hexToRgb(b.facade.tint), i * 3);
    accent.set(hexToRgb(b.facade.accent), i * 3);
    floors[i] = b.facade.floors;
    rhythm[i] = b.facade.windowRhythm;
  });
  geometry.setAttribute("instanceTint", new InstancedBufferAttribute(tint, 3));
  geometry.setAttribute("instanceAccent", new InstancedBufferAttribute(accent, 3));
  geometry.setAttribute("instanceFloors", new InstancedBufferAttribute(floors, 1));
  geometry.setAttribute("instanceRhythm", new InstancedBufferAttribute(rhythm, 1));
}

function KitPartMesh({
  kind,
  parts,
  pickIds,
  onPick,
}: {
  kind: PartKind;
  parts: BuildingPartInstance[];
  pickIds?: string[];
  onPick?: (buildingId: string) => void;
}) {
  const meshRef = useRef<InstancedMesh>(null);
  const resources = useMemo(() => createKitPartResources(kind), [kind]);
  const { geometry, material, useFacade } = resources;

  useLayoutEffect(() => {
    const mesh = meshRef.current;
    if (!mesh || typeof mesh.setMatrixAt !== "function") return;
    fillKitPartMatrices(mesh, parts, !useFacade);
    if (useFacade && geometry instanceof BoxGeometry) {
      writePartFacadeAttributes(geometry, parts);
    }
  }, [geometry, parts, useFacade]);

  useEffect(() => {
    return () => {
      disposeKitPartResources(resources);
    };
  }, [resources]);

  return (
    <instancedMesh
      ref={meshRef}
      args={[geometry, material, Math.max(parts.length, 1)]}
      castShadow
      receiveShadow={kind === "plinth" || kind === "yard"}
      frustumCulled
      onClick={
        pickIds
          ? (ev: ThreeEvent<MouseEvent>) => {
              const id = buildingIdFromInstance(ev.instanceId, pickIds);
              if (id) onPick?.(id);
            }
          : undefined
      }
    />
  );
}

function writePartFacadeAttributes(geometry: BoxGeometry, parts: BuildingPartInstance[]): void {
  const tint = new Float32Array(parts.length * 3);
  const accent = new Float32Array(parts.length * 3);
  const floors = new Float32Array(parts.length);
  const rhythm = new Float32Array(parts.length);
  parts.forEach((p, i) => {
    tint.set(hexToRgb(p.color), i * 3);
    accent.set(hexToRgb(p.accent), i * 3);
    floors[i] = p.floors;
    rhythm[i] = p.rhythm;
  });
  geometry.setAttribute("instanceTint", new InstancedBufferAttribute(tint, 3));
  geometry.setAttribute("instanceAccent", new InstancedBufferAttribute(accent, 3));
  geometry.setAttribute("instanceFloors", new InstancedBufferAttribute(floors, 1));
  geometry.setAttribute("instanceRhythm", new InstancedBufferAttribute(rhythm, 1));
}

function visualFor(id: string, tests: Record<string, BuildingTestState>): TestVisual {
  const state = tests[id];
  if (!state) return "none";
  return resolveTestVisual(state.status, state.previous, state.staleSinceEdit);
}

function TestMarkers({
  buildings,
  tests,
}: {
  buildings: SceneBuilding[];
  tests: Record<string, BuildingTestState>;
}) {
  const groups = useMemo(() => {
    const result = new Map<Exclude<TestVisual, "none">, SceneBuilding[]>();
    for (const building of buildings) {
      const visual = visualFor(building.id, tests);
      if (visual === "none") continue;
      const group = result.get(visual) ?? [];
      group.push(building);
      result.set(visual, group);
    }
    return result;
  }, [buildings, tests]);
  return (
    <group>
      {[...groups].map(([visual, group]) => (
        <TestMarkerGroup key={visual} buildings={group} visual={visual} />
      ))}
    </group>
  );
}

function TestMarkerGroup({
  buildings,
  visual,
}: {
  buildings: SceneBuilding[];
  visual: Exclude<TestVisual, "none">;
}) {
  const meshRef = useRef<InstancedMesh>(null);
  useLayoutEffect(() => {
    const mesh = meshRef.current;
    if (!mesh || typeof mesh.setMatrixAt !== "function") return;
    fillTestMarkerMatrices(mesh, buildings);
  }, [buildings]);
  const color = markerColor(visual);
  return (
    <instancedMesh ref={meshRef} args={[undefined, undefined, buildings.length]}>
      <sphereGeometry args={[0.45, 10, 10]} />
      <meshBasicMaterial color={color} fog={false} toneMapped={false} />
    </instancedMesh>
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
  const meshRef = useRef<InstancedMesh>(null);
  const geometry = useMemo(() => new BoxGeometry(1, 1, 1), []);
  useLayoutEffect(() => {
    const mesh = meshRef.current;
    if (!mesh || typeof mesh.setMatrixAt !== "function") return;
    fillMassingMatrices(mesh, model);
  }, [model]);
  useEffect(() => {
    return () => {
      geometry.dispose();
    };
  }, [geometry]);
  if (!model.massing.length) return null;
  return (
    <instancedMesh
      ref={meshRef}
      args={[geometry, undefined, Math.max(model.massing.length, 1)]}
      castShadow
      frustumCulled
    >
      <meshStandardMaterial color="#ffffff" />
    </instancedMesh>
  );
}

function Roads({ model }: { model: ReturnType<typeof buildCitySceneModel> }) {
  const meshRef = useRef<InstancedMesh>(null);
  const geometry = useMemo(() => new BoxGeometry(1, 1, 1), []);
  useLayoutEffect(() => {
    const mesh = meshRef.current;
    if (!mesh || typeof mesh.setMatrixAt !== "function") return;
    fillRoadMatrices(mesh, model.roads);
  }, [model.roads]);
  useEffect(() => {
    return () => {
      geometry.dispose();
    };
  }, [geometry]);
  if (!model.roads.edges.length) return null;
  return (
    <instancedMesh
      ref={meshRef}
      args={[geometry, undefined, Math.max(model.roads.edges.length, 1)]}
      receiveShadow
      frustumCulled
    >
      <meshStandardMaterial color="#4b5563" />
    </instancedMesh>
  );
}

function Sidewalks({ model }: { model: ReturnType<typeof buildCitySceneModel> }) {
  const meshRef = useRef<InstancedMesh>(null);
  const geometry = useMemo(() => new BoxGeometry(1, 1, 1), []);
  useLayoutEffect(() => {
    const mesh = meshRef.current;
    if (!mesh || typeof mesh.setMatrixAt !== "function") return;
    fillSidewalkMatrices(mesh, model.sidewalks);
  }, [model.sidewalks]);
  useEffect(() => {
    return () => {
      geometry.dispose();
    };
  }, [geometry]);
  if (!model.sidewalks.length) return null;
  return (
    <instancedMesh
      ref={meshRef}
      args={[geometry, undefined, Math.max(model.sidewalks.length, 1)]}
      receiveShadow
      frustumCulled
    >
      <meshStandardMaterial color="#d6d3d1" roughness={0.85} />
    </instancedMesh>
  );
}

function Water({ model }: { model: ReturnType<typeof buildCitySceneModel> }) {
  const meshRef = useRef<InstancedMesh>(null);
  const geometry = useMemo(() => new PlaneGeometry(1, 1), []);
  useLayoutEffect(() => {
    const mesh = meshRef.current;
    if (!mesh || typeof mesh.setMatrixAt !== "function") return;
    fillWaterMatrices(mesh, model.water);
  }, [model.water]);
  useEffect(() => {
    return () => {
      geometry.dispose();
    };
  }, [geometry]);
  if (!model.water.length) return null;
  return (
    <instancedMesh
      ref={meshRef}
      args={[geometry, undefined, Math.max(model.water.length, 1)]}
      frustumCulled
    >
      <meshStandardMaterial color="#3b82a0" transparent opacity={0.85} />
    </instancedMesh>
  );
}

function Lots({ model }: { model: ReturnType<typeof buildCitySceneModel> }) {
  const lotRef = useRef<InstancedMesh>(null);
  const treeRef = useRef<InstancedMesh>(null);
  const lotGeo = useMemo(() => new PlaneGeometry(1, 1), []);
  const treeGeo = useMemo(() => new ConeGeometry(0.7, 2.2, 8), []);
  const treeCount = useMemo(
    () =>
      model.lots.reduce((sum, lot) => {
        if (lot.kind === "park") return sum + 3;
        if (lot.kind === "trees") return sum + 2;
        return sum;
      }, 0),
    [model.lots],
  );
  useLayoutEffect(() => {
    if (lotRef.current && typeof lotRef.current.setMatrixAt === "function") {
      fillLotMatrices(lotRef.current, model.lots);
    }
    if (treeRef.current && typeof treeRef.current.setMatrixAt === "function") {
      fillTreeMatrices(treeRef.current, model.lots);
    }
  }, [model.lots]);
  useEffect(() => {
    return () => {
      lotGeo.dispose();
      treeGeo.dispose();
    };
  }, [lotGeo, treeGeo]);
  if (!model.lots.length) return null;
  return (
    <group>
      <instancedMesh
        ref={lotRef}
        args={[lotGeo, undefined, Math.max(model.lots.length, 1)]}
        frustumCulled
      >
        <meshStandardMaterial color="#ffffff" />
      </instancedMesh>
      {treeCount > 0 ? (
        <instancedMesh
          ref={treeRef}
          args={[treeGeo, undefined, treeCount]}
          castShadow
          frustumCulled
        >
          <meshStandardMaterial color="#166534" />
        </instancedMesh>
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
  const dummy = useMemo(() => new Matrix4(), []);
  useFrame((_, dt) => {
    updater.step(dt);
    const mesh = meshRef.current;
    if (!mesh || typeof mesh.setMatrixAt !== "function") return;
    for (let i = 0; i < updater.cars.length; i++) {
      dummy.fromArray(updater.matrices, i * 16);
      mesh.setMatrixAt(i, dummy);
    }
    mesh.instanceMatrix.needsUpdate = true;
    mesh.computeBoundingSphere();
  });
  if (!updater.cars.length) return null;
  return (
    <instancedMesh ref={meshRef} args={[undefined, undefined, updater.cars.length]} castShadow>
      <boxGeometry args={[1, 1, 1]} />
      <meshStandardMaterial color="#f59e0b" />
    </instancedMesh>
  );
}
