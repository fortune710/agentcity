import { useFrame, useThree } from "@react-three/fiber";
import { useEffect, useMemo, useRef, type RefObject } from "react";
import {
  AmbientLight,
  Color,
  DirectionalLight,
  Fog,
  HemisphereLight,
  Vector3,
  type Camera,
} from "three";
import type { TimeOfDay, WeatherKind } from "../../state/weather";
import { atmosphereFor, createCrossfade, fogRange, type Atmosphere } from "./atmosphere";
import { SHARED_SHADE, SHARED_TINT } from "./atmosphereUniforms";
import type { CitySceneModel } from "./sceneModel";
import { cityShadowBounds } from "./shadows";
import { SunLight } from "./WebGL2Effects";

const SKY = "#8eb6c9";
const forward = new Vector3();
const corner = new Vector3();

/** Owns the sky, fog and lights, and cross-fades them to the chosen weather and time. */
export function AtmosphereRig({
  weather,
  timeOfDay,
  settled,
  look,
  model,
  reducedEffects,
  shadowMapSize,
}: {
  weather: WeatherKind;
  timeOfDay: TimeOfDay;
  /** Changes made before this turns true appear at once; later ones cross-fade. */
  settled: boolean;
  /** Receives the blended values each frame, for the precipitation emitters. */
  look: RefObject<Atmosphere>;
  model: CitySceneModel;
  reducedEffects: boolean;
  shadowMapSize: number;
}) {
  const camera = useThree((s) => s.camera);
  const background = useRef<Color>(null);
  const fog = useRef<Fog>(null);
  const sun = useRef<DirectionalLight>(null);
  const ambient = useRef<AmbientLight>(null);
  const hemisphere = useRef<HemisphereLight>(null);
  const bounds = useMemo(() => cityShadowBounds(model.buildings), [model.buildings]);
  const fade = useMemo(() => createCrossfade(atmosphereFor("clear", "daylight")), []);
  const fading = useRef(false);

  useEffect(() => {
    const target = atmosphereFor(weather, timeOfDay);
    fade.retarget(target);
    if (!fading.current) fade.step(Number.POSITIVE_INFINITY);
    fading.current = settled;
  }, [fade, weather, timeOfDay, settled]);

  useFrame((_, dt) => {
    const next = fade.step(dt);
    look.current = next;
    SHARED_TINT.value.set(next.tint);
    SHARED_SHADE.value = next.shadow;
    if (background.current instanceof Color) background.current.set(next.sky);
    if (ambient.current instanceof AmbientLight) ambient.current.intensity = next.ambient;
    if (hemisphere.current instanceof HemisphereLight) {
      hemisphere.current.intensity = next.skyLight;
    }
    applySun(sun.current, next);
    applyFog(fog.current, camera, bounds, next);
  });

  return (
    <>
      <color ref={background} attach="background" args={[SKY]} />
      <fog ref={fog} attach="fog" args={[SKY, 1, 1e7]} />
      <ambientLight ref={ambient} />
      <SunLight
        lightRef={sun}
        model={model}
        reducedEffects={reducedEffects}
        shadowMapSize={shadowMapSize}
      />
      <hemisphereLight ref={hemisphere} args={["#dcecf8", "#4a6d7c", 0.35]} />
    </>
  );
}

function applySun(light: DirectionalLight | null, look: Atmosphere): void {
  if (!(light instanceof DirectionalLight)) return;
  light.color.set(look.sun);
  light.intensity = look.sunIntensity;
  light.shadow.intensity = look.shadow;
  light.shadow.radius = 1 + (1 - look.shadow) * 4;
}

function applyFog(
  fog: Fog | null,
  camera: Camera,
  bounds: ReturnType<typeof cityShadowBounds>,
  look: Atmosphere,
): void {
  if (!(fog instanceof Fog)) return;
  camera.getWorldDirection(forward);
  let front = Infinity;
  let back = -Infinity;
  for (const x of [bounds.minX, bounds.maxX]) {
    for (const z of [bounds.minZ, bounds.maxZ]) {
      const depth = corner.set(x, 0, z).sub(camera.position).dot(forward);
      front = Math.min(front, depth);
      back = Math.max(back, depth);
    }
  }
  const span = Math.max(back - front, 8);
  const range = fogRange(look.fog, (front + back) / 2, span);
  fog.color.set(look.sky);
  fog.near = range.near;
  fog.far = range.far;
}
