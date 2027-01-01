import { useFrame } from "@react-three/fiber";
import { useEffect, useLayoutEffect, useMemo, useRef } from "react";
import { Color, Object3D, type InstancedMesh } from "three";
import { lampPosition, rigBoxes } from "./rigs";
import type { SceneBuilding } from "./sceneModel";
import { shadedBox, truckColor } from "./truckFleet";

/** Beyond this the skyline is unreadable. */
const MAX_RIGS = 12;
const MAX_BOXES = 768;
const MAX_LAMPS = 24;

/** Every rig shares one instanced draw call, and every test lamp another. */
export function Rigs({
  buildings,
  levels,
  sessions,
  lamps,
  steadyLamp,
}: {
  buildings: SceneBuilding[];
  levels: Record<string, number>;
  sessions: Record<string, string[]>;
  lamps: string[];
  steadyLamp: boolean;
}) {
  const rigs = useRef<InstancedMesh>(null);
  const bulbs = useRef<InstancedMesh>(null);
  const geometry = useMemo(() => shadedBox([1, 1, 1], [0, 0, 0], "#ffffff"), []);
  const scratch = useMemo(() => ({ object: new Object3D(), color: new Color() }), []);
  useEffect(
    () => () => {
      geometry.dispose();
    },
    [geometry],
  );

  useLayoutEffect(() => {
    const mesh = rigs.current;
    if (!mesh || typeof mesh.setMatrixAt !== "function") return;
    const boxes = buildings
      .filter((building) => levels[building.id] !== undefined)
      .slice(0, MAX_RIGS)
      .flatMap((building) =>
        rigBoxes(building, levels[building.id] ?? 0, (sessions[building.id] ?? []).map(truckColor)),
      )
      .slice(0, MAX_BOXES);
    const { object, color } = scratch;
    boxes.forEach((part, i) => {
      object.position.set(part.x, part.y, part.z);
      object.scale.set(part.sx, part.sy, part.sz);
      object.updateMatrix();
      mesh.setMatrixAt(i, object.matrix);
      mesh.setColorAt(i, color.set(part.color));
    });
    mesh.count = boxes.length;
    mesh.instanceMatrix.needsUpdate = true;
    if (mesh.instanceColor) mesh.instanceColor.needsUpdate = true;
    mesh.computeBoundingSphere();
  }, [buildings, levels, sessions, scratch]);

  useFrame(({ clock }) => {
    const mesh = bulbs.current;
    if (!mesh || typeof mesh.setMatrixAt !== "function") return;
    const lit = steadyLamp || Math.floor(clock.elapsedTime * 3) % 2 === 0;
    const { object, color } = scratch;
    const targets = buildings.filter((building) => lamps.includes(building.id)).slice(0, MAX_LAMPS);
    targets.forEach((building, i) => {
      const { x, y, z } = lampPosition(building);
      object.position.set(x, y, z);
      object.scale.setScalar(lit ? 0.8 : 0.45);
      object.updateMatrix();
      mesh.setMatrixAt(i, object.matrix);
      mesh.setColorAt(i, color.set(lit ? "#ff2d2d" : "#7f1d1d"));
    });
    mesh.count = targets.length;
    mesh.instanceMatrix.needsUpdate = true;
    if (mesh.instanceColor) mesh.instanceColor.needsUpdate = true;
    mesh.computeBoundingSphere();
  });

  return (
    <group>
      <instancedMesh ref={rigs} args={[geometry, undefined, MAX_BOXES]} castShadow>
        <meshBasicMaterial vertexColors toneMapped={false} fog={false} />
      </instancedMesh>
      <instancedMesh ref={bulbs} args={[undefined, undefined, MAX_LAMPS]}>
        <boxGeometry args={[1, 1, 1]} />
        <meshBasicMaterial toneMapped={false} fog={false} />
      </instancedMesh>
    </group>
  );
}
