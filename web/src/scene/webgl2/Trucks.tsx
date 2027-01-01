import { useFrame } from "@react-three/fiber";
import { useEffect, useMemo, useRef } from "react";
import { CanvasTexture, Color, Object3D, type InstancedMesh } from "three";
import type { Truck } from "../../state/crewController";
import type { CitySceneModel } from "./sceneModel";
import { createFleet, overflowBadges, truckGeometry } from "./truckFleet";

const MAX_TRUCKS = 24;
const BEACON_X = 0.68;
const BEACON_Y = 1.37;
/** Reads as a utility truck next to the 1.2-long ambient cars. */
const TRUCK_SCALE = 1.25;

export function Trucks({
  model,
  trucks,
  steadyBeacon,
}: {
  model: CitySceneModel;
  trucks: Truck[];
  steadyBeacon: boolean;
}) {
  const bodies = useRef<InstancedMesh>(null);
  const beacons = useRef<InstancedMesh>(null);
  const fleet = useMemo(() => createFleet(model), [model]);
  const geometry = useMemo(() => truckGeometry(), []);
  const scratch = useMemo(() => ({ object: new Object3D(), color: new Color() }), []);
  useEffect(
    () => () => {
      geometry.dispose();
    },
    [geometry],
  );

  useFrame(({ clock }, dt) => {
    const body = bodies.current;
    const beacon = beacons.current;
    if (!body || !beacon || typeof body.setMatrixAt !== "function") return;
    const draws = fleet.frame(trucks, dt * 1000).slice(0, MAX_TRUCKS);
    const lit = steadyBeacon || Math.floor(clock.elapsedTime * 4) % 2 === 0;
    const { object, color } = scratch;
    draws.forEach((draw, i) => {
      object.position.set(draw.x, 0.05, draw.z);
      object.rotation.set(0, draw.heading, 0);
      object.scale.setScalar(TRUCK_SCALE);
      object.updateMatrix();
      body.setMatrixAt(i, object.matrix);
      body.setColorAt(i, color.set(draw.color));
      object.translateX(BEACON_X);
      object.translateY(BEACON_Y);
      object.updateMatrix();
      beacon.setMatrixAt(i, object.matrix);
      beacon.setColorAt(i, color.set(lit ? "#fff7ed" : "#ea580c"));
    });
    for (const mesh of [body, beacon]) {
      mesh.count = draws.length;
      mesh.instanceMatrix.needsUpdate = true;
      if (mesh.instanceColor) mesh.instanceColor.needsUpdate = true;
      mesh.computeBoundingSphere();
    }
  });

  return (
    <group>
      <instancedMesh ref={bodies} args={[geometry, undefined, MAX_TRUCKS]} castShadow>
        <meshBasicMaterial vertexColors toneMapped={false} fog={false} />
      </instancedMesh>
      <instancedMesh ref={beacons} args={[undefined, undefined, MAX_TRUCKS]}>
        <boxGeometry args={[0.24, 0.18, 0.42]} />
        <meshBasicMaterial toneMapped={false} fog={false} />
      </instancedMesh>
      {overflowBadges(model, trucks).map((badge) => (
        <Badge key={badge.buildingId} {...badge} />
      ))}
    </group>
  );
}

function badgeTexture(label: string): CanvasTexture | null {
  if (typeof CanvasRenderingContext2D === "undefined") return null;
  const canvas = document.createElement("canvas");
  canvas.width = 128;
  canvas.height = 72;
  const context = canvas.getContext("2d");
  if (!context) return null;
  context.fillStyle = "#111827";
  context.fillRect(0, 0, 128, 72);
  context.fillStyle = "#ffffff";
  context.font = "bold 48px sans-serif";
  context.textAlign = "center";
  context.textBaseline = "middle";
  context.fillText(label, 64, 38);
  return new CanvasTexture(canvas);
}

function Badge({ count, x, z }: { count: number; x: number; z: number }) {
  const texture = useMemo(() => badgeTexture(`+${String(count)}`), [count]);
  useEffect(() => () => texture?.dispose(), [texture]);
  if (!texture) return null;
  return (
    <sprite position={[x, 2.8, z]} scale={[1.6, 0.9, 1]} renderOrder={10}>
      <spriteMaterial map={texture} depthTest={false} />
    </sprite>
  );
}
