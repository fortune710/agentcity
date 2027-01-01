import { craneLayout } from "./construction";
import type { SceneBuilding } from "./sceneModel";

/** Beyond this the skyline is unreadable and each crane costs four draw calls. */
const MAX_CRANES = 8;

export function Cranes({
  buildings,
  levels,
}: {
  buildings: SceneBuilding[];
  levels: Record<string, number>;
}) {
  return (
    <group>
      {buildings
        .filter((building) => levels[building.id] !== undefined)
        .slice(0, MAX_CRANES)
        .map((building) => (
          <Crane key={building.id} building={building} level={levels[building.id] ?? 0} />
        ))}
    </group>
  );
}

function Crane({ building, level }: { building: SceneBuilding; level: number }) {
  const { mast, jib, hook } = craneLayout(building, level);
  return (
    <group>
      <Beam position={[mast.x, mast.height / 2, mast.z]} size={[0.28, mast.height, 0.28]} />
      <Beam position={[jib.x, jib.y, mast.z]} size={[jib.length, 0.22, 0.22]} />
      <Beam position={[hook.x, (jib.y + hook.y) / 2, mast.z]} size={[0.06, jib.y - hook.y, 0.06]} />
      <Beam position={[hook.x, hook.y, mast.z]} size={[0.5, 0.35, 0.5]} />
    </group>
  );
}

function Beam({
  position,
  size,
}: {
  position: [number, number, number];
  size: [number, number, number];
}) {
  return (
    <mesh position={position} castShadow>
      <boxGeometry args={size} />
      <meshStandardMaterial color="#facc15" emissive="#a16207" emissiveIntensity={0.35} />
    </mesh>
  );
}
