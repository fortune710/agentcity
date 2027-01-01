import { Matrix4, type InstancedMesh } from "three";
import type { SceneBuilding } from "./sceneModel";

type MarkerBuilding = Pick<SceneBuilding, "x" | "z" | "w" | "d" | "height">;

/** Updates one instance per building; each marker is anchored above its roof. */
export function fillTestMarkerMatrices(
  mesh: InstancedMesh,
  buildings: readonly MarkerBuilding[],
): void {
  const matrix = new Matrix4();
  buildings.forEach((building, index) => {
    matrix.makeTranslation(
      building.x + building.w / 2,
      building.height + 1.1,
      building.z + building.d / 2,
    );
    mesh.setMatrixAt(index, matrix);
  });
  mesh.count = buildings.length;
  mesh.instanceMatrix.needsUpdate = true;
  mesh.computeBoundingSphere();
}
