import { describe, expect, it } from "vitest";
import { InstancedMesh, Matrix4, MeshBasicMaterial, SphereGeometry, Vector3 } from "three";
import { fillTestMarkerMatrices } from "./testMarkers";

describe("test marker instances", () => {
  it("places each marker above its building and updates the instance count", () => {
    const mesh = new InstancedMesh(new SphereGeometry(0.45), new MeshBasicMaterial(), 3);
    fillTestMarkerMatrices(mesh, [
      { x: 1, z: 2, w: 4, d: 6, height: 10 },
      { x: -2, z: 3, w: 2, d: 2, height: 5 },
    ]);
    expect(mesh.count).toBe(2);
    const matrix = new Matrix4();
    mesh.getMatrixAt(0, matrix);
    const first = new Vector3().setFromMatrixPosition(matrix);
    expect(first.x).toBeCloseTo(3);
    expect(first.y).toBeCloseTo(11.1);
    expect(first.z).toBeCloseTo(5);
    mesh.getMatrixAt(1, matrix);
    const second = new Vector3().setFromMatrixPosition(matrix);
    expect(second.x).toBeCloseTo(-1);
    expect(second.y).toBeCloseTo(6.1);
    expect(second.z).toBeCloseTo(4);
    mesh.geometry.dispose();
    mesh.material.dispose();
  });
});
