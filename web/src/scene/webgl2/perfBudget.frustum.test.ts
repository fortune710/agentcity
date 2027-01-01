import { OrthographicCamera, Vector3 } from "three";
import { describe, expect, it } from "vitest";
import {
  aabbVisible,
  benchmarkCountFromQuery,
  cameraFraming,
  qualityFromQuery,
  shouldUseCityDistrictLOD,
} from "./perfBudget";

describe("perfBudget helpers", () => {
  it("keeps overlapping AABBs and culls boxes outside the view", () => {
    const view = { minX: 0, minZ: 0, maxX: 10, maxZ: 10 };
    expect(aabbVisible({ minX: 2, minZ: 2, maxX: 4, maxZ: 4 }, view)).toBe(true);
    expect(aabbVisible({ minX: 20, minZ: 20, maxX: 22, maxZ: 22 }, view)).toBe(false);
  });

  it("parses quality and benchmark query overrides", () => {
    expect(qualityFromQuery("?renderer=webgl2&quality=low")).toBe("low");
    expect(qualityFromQuery("?quality=auto")).toBeNull();
    expect(benchmarkCountFromQuery("?benchmark=1")).toBe(5000);
    expect(benchmarkCountFromQuery("?benchmark=5000")).toBe(5000);
    expect(benchmarkCountFromQuery("")).toBeNull();
    expect(benchmarkCountFromQuery("?benchmark=0.5")).toBeNull();
    expect(benchmarkCountFromQuery("?benchmark=1e100")).toBeNull();
    expect(benchmarkCountFromQuery("?benchmark=10001")).toBeNull();
    expect(benchmarkCountFromQuery("?benchmark=10000")).toBe(10000);
  });

  it("reframes the camera from the live city extent", () => {
    const framing = cameraFraming({ cx: 80, cz: 40, span: 100 }, 120);
    expect(framing.lookAt[0]).toBe(80);
    expect(framing.lookAt[2]).toBe(40);
    expect(framing.position[0]).toBeGreaterThan(80);
    expect(framing.zoom).toBeGreaterThan(5);
  });

  it.each([
    ["a large square city", 400, 400],
    ["a long thin city", 2800, 12],
    ["a deep narrow city", 60, 700],
  ])("frames %s whole", (_name, width, depth) => {
    const viewport = { width: 1280, height: 700 };
    const extent = { cx: width / 2, cz: depth / 2, span: Math.max(width, depth), width, depth };
    const framing = cameraFraming({ ...extent, height: 30 }, 776, viewport);
    const camera = new OrthographicCamera(-640, 640, 350, -350, 0.1, framing.far);
    camera.position.set(...framing.position);
    camera.zoom = framing.zoom;
    camera.lookAt(...framing.lookAt);
    camera.updateProjectionMatrix();
    camera.updateMatrixWorld();
    for (const x of [0, width]) {
      for (const y of [0, 30]) {
        for (const z of [0, depth]) {
          const ndc = new Vector3(x, y, z).project(camera);
          // Inside the screen and between the near and far planes.
          expect(Math.max(Math.abs(ndc.x), Math.abs(ndc.y), Math.abs(ndc.z))).toBeLessThan(1);
        }
      }
    }
  });

  it("keeps the ground in front of the camera in a tall window", () => {
    const viewport = { width: 500, height: 900 };
    const extent = { cx: 150, cz: 150, span: 300, width: 300, depth: 300 };
    const framing = cameraFraming(extent, 776, viewport);
    const camera = new OrthographicCamera(-250, 250, 450, -450, 0.1, framing.far);
    camera.position.set(...framing.position);
    camera.zoom = framing.zoom;
    camera.lookAt(...framing.lookAt);
    camera.updateProjectionMatrix();
    camera.updateMatrixWorld();
    // The bottom of the near plane is above ground, so no ground is cut off.
    expect(new Vector3(0, -1, -1).unproject(camera).y).toBeGreaterThan(0);
  });

  it("keeps the close-up framing for a city that fits the default zoom", () => {
    const extent = { cx: 20, cz: 20, span: 40, width: 40, depth: 40, height: 30 };
    const framing = cameraFraming(extent, 48, { width: 1280, height: 700 });
    expect(framing.zoom).toBe(900 / 40);
  });

  it("keeps buildings visible at the fitted camera distance", () => {
    expect(shouldUseCityDistrictLOD(140, 140)).toBe(false);
    expect(shouldUseCityDistrictLOD(250, 140)).toBe(true);
  });
});
