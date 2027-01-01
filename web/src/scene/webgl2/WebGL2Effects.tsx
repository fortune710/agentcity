import { useFrame, useThree } from "@react-three/fiber";
import { useEffect, useLayoutEffect, useMemo, useRef, type RefObject } from "react";
import {
  DoubleSide,
  Matrix4,
  Mesh,
  OrthographicCamera,
  PlaneGeometry,
  Scene,
  Vector2,
  WebGLRenderTarget,
  Vector3,
  type Camera,
  type DirectionalLight,
  type InstancedMesh,
  type ShaderMaterial,
} from "three";
import { resolveTestVisual } from "../testEffects";
import type { Atmosphere } from "./atmosphere";
import { createContactShadowMaterial, fillContactShadowMatrices } from "./contactShadows";
import { captureSceneDrawCalls } from "./sceneDrawCalls";
import {
  createParticlePool,
  testVisualParticleKinds,
  type ParticleKind,
  type ParticlePool,
} from "./particlePools";
import type { CitySceneModel, SceneBuilding } from "./sceneModel";
import { cityShadowBounds, configureSunShadows, type ShadowLightLike } from "./shadows";
import {
  createTiltShiftBlurMaterial,
  createTiltShiftCompositeMaterial,
  createTiltShiftPass,
  TILT_SHIFT_DEFAULTS,
} from "./tiltShiftPass";
import { createWaterMaterial } from "./waterMaterial";
import type { BuildingTestState } from "./WebGL2Scene";

const dummy = new Matrix4();
const dummyPos = new Vector3();
const dummyScale = new Vector3();

function asShadowLight(value: unknown): ShadowLightLike | null {
  if (!value || typeof value !== "object") return null;
  const light = value as Partial<ShadowLightLike>;
  if (!light.shadow || typeof light.shadow.mapSize.set !== "function") return null;
  return light as ShadowLightLike;
}

export function SunLight({
  lightRef,
  model,
  reducedEffects,
  shadowMapSize,
}: {
  lightRef: RefObject<DirectionalLight | null>;
  model: CitySceneModel;
  reducedEffects: boolean;
  shadowMapSize: number;
}) {
  const gl = useThree((s) => s.gl);
  useEffect(() => {
    const light = asShadowLight(lightRef.current);
    if (!light) return;
    configureSunShadows(
      gl,
      light,
      cityShadowBounds(model.buildings),
      reducedEffects,
      shadowMapSize,
    );
  }, [gl, lightRef, model.buildings, reducedEffects, shadowMapSize]);
  return <directionalLight ref={lightRef} position={[40, 80, 20]} castShadow />;
}

export function ContactShadows({ buildings }: { buildings: SceneBuilding[] }) {
  const meshRef = useRef<InstancedMesh>(null);
  const material = useMemo(() => createContactShadowMaterial(), []);
  const geometry = useMemo(() => new PlaneGeometry(1, 1), []);
  useLayoutEffect(() => {
    const mesh = meshRef.current;
    if (!mesh || typeof mesh.setMatrixAt !== "function") return;
    fillContactShadowMatrices(mesh, buildings);
  }, [buildings]);
  useEffect(() => {
    return () => {
      material.dispose();
      geometry.dispose();
    };
  }, [geometry, material]);
  if (!buildings.length) return null;
  return (
    <instancedMesh
      ref={meshRef}
      args={[geometry, material, Math.max(buildings.length, 1)]}
      frustumCulled
    />
  );
}

export function ShaderWater({ model }: { model: CitySceneModel }) {
  const material = useMemo(() => createWaterMaterial(), []);
  useFrame(({ clock }) => {
    const time = material.uniforms.uTime;
    if (time) time.value = clock.elapsedTime;
  });
  useEffect(() => {
    return () => {
      material.dispose();
    };
  }, [material]);
  return (
    <group>
      {model.water.map((plane) => (
        <mesh
          key={`${String(plane.x)}:${String(plane.z)}:${String(plane.w)}`}
          rotation={[-Math.PI / 2, 0, 0]}
          position={[plane.x + plane.w / 2, 0.02, plane.z + plane.d / 2]}
          material={material}
        >
          <planeGeometry args={[plane.w, plane.d]} />
        </mesh>
      ))}
    </group>
  );
}

function spawnWeather(
  pool: ParticlePool,
  kind: ParticleKind,
  bounds: CitySceneModel,
  target: number,
): void {
  const city = cityShadowBounds(bounds.buildings);
  while (pool.liveCount < target) {
    const x = city.minX + Math.random() * Math.max(city.maxX - city.minX, 8);
    const z = city.minZ + Math.random() * Math.max(city.maxZ - city.minZ, 8);
    const y = kind === "rain" ? 18 + Math.random() * 10 : 14 + Math.random() * 8;
    pool.spawn({
      x,
      y,
      z,
      life: kind === "rain" ? 1.4 : 4.5,
      vx: kind === "rain" ? 1.2 : 0.3,
      vz: kind === "snow" ? 0.2 : 0,
    });
  }
}

function writePoolMatrices(mesh: InstancedMesh, pool: ParticlePool, camera: Camera): void {
  let i = 0;
  for (const p of pool.particles) {
    if (!p.alive) continue;
    dummy.compose(
      dummyPos.set(p.x, p.y, p.z),
      camera.quaternion,
      dummyScale.set(kindScaleX(pool.kind, p.size), kindScaleY(pool.kind, p.size), p.size),
    );
    mesh.setMatrixAt(i, dummy);
    i += 1;
  }
  mesh.count = i;
  mesh.instanceMatrix.needsUpdate = true;
}

function kindScaleX(kind: ParticleKind, size: number): number {
  if (kind === "rain") return size * 0.35;
  return size;
}

function kindScaleY(kind: ParticleKind, size: number): number {
  if (kind === "rain") return size * 4.2;
  if (kind === "flame") return size * 1.6;
  return size;
}

function particleColor(kind: ParticleKind): string {
  switch (kind) {
    case "flame":
      return "#fb923c";
    case "smoke":
      return "#78716c";
    case "steam":
      return "#e0f2fe";
    case "rain":
      return "#93c5fd";
    case "snow":
      return "#f8fafc";
  }
}

export function WeatherParticles({
  model,
  look,
  reducedEffects,
}: {
  model: CitySceneModel;
  look: RefObject<Atmosphere>;
  reducedEffects: boolean;
}) {
  return (
    <group>
      {(["rain", "snow"] as const).map((kind) => (
        <PoolBillboards
          key={kind}
          kind={kind}
          reducedEffects={reducedEffects}
          model={model}
          mode="weather"
          look={look}
        />
      ))}
    </group>
  );
}

export function TestParticles({
  model,
  tests,
  reducedEffects,
}: {
  model: CitySceneModel;
  tests: Record<string, BuildingTestState>;
  reducedEffects: boolean;
}) {
  return (
    <group>
      {model.buildings.map((building) => {
        const state = tests[building.id];
        const visual = state
          ? resolveTestVisual(state.status, state.previous, state.staleSinceEdit)
          : "none";
        const kinds = testVisualParticleKinds(visual);
        return kinds.map((kind) => (
          <PoolBillboards
            key={`${building.id}:${kind}`}
            kind={kind}
            reducedEffects={reducedEffects}
            model={model}
            mode="building"
            building={building}
          />
        ));
      })}
    </group>
  );
}

function PoolBillboards({
  kind,
  reducedEffects,
  model,
  mode,
  building,
  look,
}: {
  kind: ParticleKind;
  reducedEffects: boolean;
  model: CitySceneModel;
  mode: "weather" | "building";
  building?: SceneBuilding;
  look?: RefObject<Atmosphere>;
}) {
  const meshRef = useRef<InstancedMesh>(null);
  const camera = useThree((s) => s.camera);
  const pool = useMemo(() => createParticlePool(kind, reducedEffects), [kind, reducedEffects]);
  useFrame((_, dt) => {
    const amount = kind === "rain" || kind === "snow" ? (look?.current[kind] ?? 0) : 0;
    if (mode === "weather") spawnWeather(pool, kind, model, Math.round(pool.cap * amount));
    else if (building) spawnBuilding(pool, kind, building);
    pool.step(dt);
    const mesh = meshRef.current;
    if (!mesh || typeof mesh.setMatrixAt !== "function") return;
    writePoolMatrices(mesh, pool, camera);
    mesh.visible = mesh.count > 0;
  });
  return (
    <instancedMesh ref={meshRef} args={[undefined, undefined, pool.cap]} frustumCulled={false}>
      <planeGeometry args={[1, 1]} />
      <meshBasicMaterial
        color={particleColor(kind)}
        transparent
        opacity={kind === "smoke" ? 0.45 : 0.85}
        depthWrite={false}
        side={DoubleSide}
        fog={mode === "weather"}
      />
    </instancedMesh>
  );
}

function spawnBuilding(pool: ParticlePool, kind: ParticleKind, building: SceneBuilding): void {
  const rate = kind === "flame" ? 3 : 2;
  for (let n = 0; n < rate; n++) {
    if (pool.liveCount >= Math.min(pool.cap, 18)) break;
    pool.spawn({
      x: building.x + building.w / 2 + (Math.random() - 0.5) * building.w * 0.4,
      y: building.height + 0.4,
      z: building.z + building.d / 2 + (Math.random() - 0.5) * building.d * 0.4,
      life: kind === "smoke" ? 1.6 : 0.7,
      vx: (Math.random() - 0.5) * 0.4,
      vz: (Math.random() - 0.5) * 0.4,
    });
  }
}

export function TiltShiftRig({ reducedEffects }: { reducedEffects: boolean }) {
  const { gl, scene, camera, size } = useThree();
  const resources = useMemo(() => {
    const pass = createTiltShiftPass(size.width, size.height);
    const sharp = new WebGLRenderTarget(size.width, size.height);
    const blurA = new WebGLRenderTarget(size.width, size.height);
    const blurB = new WebGLRenderTarget(size.width, size.height);
    const blurH = createTiltShiftBlurMaterial(new Vector2(1, 0));
    const blurV = createTiltShiftBlurMaterial(new Vector2(0, 1));
    const composite = createTiltShiftCompositeMaterial();
    const quadScene = new Scene();
    const quadCam = new OrthographicCamera(-1, 1, 1, -1, 0, 1);
    const quad = new Mesh(new PlaneGeometry(2, 2), blurH);
    quadScene.add(quad);
    return { pass, sharp, blurA, blurB, blurH, blurV, composite, quadScene, quadCam, quad };
  }, [size.height, size.width]);

  useEffect(() => {
    resources.pass.resize(size.width, size.height);
    resources.sharp.setSize(size.width, size.height);
    resources.blurA.setSize(size.width, size.height);
    resources.blurB.setSize(size.width, size.height);
  }, [resources, size.height, size.width]);

  useEffect(() => {
    const maxBlur = reducedEffects
      ? TILT_SHIFT_DEFAULTS.reducedBlurPx
      : TILT_SHIFT_DEFAULTS.maxBlurPx;
    const uniform = resources.composite.uniforms.uMaxBlur;
    if (uniform) uniform.value = maxBlur;
  }, [reducedEffects, resources.composite]);

  useEffect(() => {
    return () => {
      resources.pass.dispose();
      resources.sharp.dispose();
      resources.blurA.dispose();
      resources.blurB.dispose();
      resources.blurH.dispose();
      resources.blurV.dispose();
      resources.composite.dispose();
      resources.quad.geometry.dispose();
    };
  }, [resources]);

  useFrame(() => {
    if (typeof gl.setRenderTarget !== "function") return;
    const texelX = 1 / Math.max(size.width, 1);
    const texelY = 1 / Math.max(size.height, 1);
    setTexel(resources.blurH, texelX, texelY);
    setTexel(resources.blurV, texelX, texelY);
    gl.setRenderTarget(resources.sharp);
    gl.render(scene, camera);
    captureSceneDrawCalls(gl.info.render.calls);
    blit(
      gl,
      resources.quadScene,
      resources.quadCam,
      resources.quad,
      resources.blurH,
      resources.sharp.texture,
      resources.blurA,
    );
    blit(
      gl,
      resources.quadScene,
      resources.quadCam,
      resources.quad,
      resources.blurV,
      resources.blurA.texture,
      resources.blurB,
    );
    const sharp = resources.composite.uniforms.tSharp;
    const blur = resources.composite.uniforms.tBlur;
    if (sharp) sharp.value = resources.sharp.texture;
    if (blur) blur.value = resources.blurB.texture;
    resources.quad.material = resources.composite;
    gl.setRenderTarget(null);
    gl.render(resources.quadScene, resources.quadCam);
  }, 1);

  return null;
}

function setTexel(material: ShaderMaterial, x: number, y: number): void {
  const texel = material.uniforms.uTexel;
  if (texel?.value instanceof Vector2) texel.value.set(x, y);
}

function blit(
  gl: {
    setRenderTarget: (t: WebGLRenderTarget | null) => void;
    render: (s: Scene, c: OrthographicCamera) => void;
  },
  quadScene: Scene,
  quadCam: OrthographicCamera,
  quad: Mesh,
  material: ShaderMaterial,
  input: WebGLRenderTarget["texture"],
  output: WebGLRenderTarget,
): void {
  const diffuse = material.uniforms.tDiffuse;
  if (diffuse) diffuse.value = input;
  quad.material = material;
  gl.setRenderTarget(output);
  gl.render(quadScene, quadCam);
}
