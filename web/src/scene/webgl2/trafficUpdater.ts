import { Matrix4, Quaternion, Vector3 } from "three";
import type { TrafficCar } from "../ambientTraffic";
import type { RoadGraph } from "../roadGraph";

const HEADWAY = 0.05;
const scratchMatrix = new Matrix4();
const scratchPos = new Vector3();
const scratchQuat = new Quaternion();
const scratchScale = new Vector3(1.2, 0.6, 0.7);
const scratchDir = new Vector3();
const axisX = new Vector3(1, 0, 0);

export interface TrafficUpdater {
  cars: TrafficCar[];
  matrices: Float32Array;
  step: (dt: number) => void;
}

interface Lane {
  ax: number;
  az: number;
  bx: number;
  bz: number;
}

function wrap01(t: number): number {
  const wrapped = t % 1;
  return wrapped < 0 ? wrapped + 1 : wrapped;
}

function laneGap(a: number, b: number): number {
  const gap = Math.abs(a - b);
  return Math.min(gap, 1 - gap);
}

export function createTrafficUpdater(graph: RoadGraph, seed: TrafficCar[]): TrafficUpdater {
  const cars = seed.map((car) => ({ ...car }));
  const matrices = new Float32Array(cars.length * 16);
  const nodes = new Map(graph.nodes.map((n) => [n.id, n.pos]));
  const lanes = new Map<string, Lane>();
  for (const edge of graph.edges) {
    const from = nodes.get(edge.from);
    const to = nodes.get(edge.to);
    if (!from || !to) continue;
    lanes.set(edge.id, { ax: from.x, az: from.z, bx: to.x, bz: to.z });
  }

  const writeMatrices = () => {
    for (let i = 0; i < cars.length; i++) {
      const car = cars[i];
      if (!car) continue;
      const lane = lanes.get(car.edgeId);
      if (!lane) continue;
      const x = lane.ax + (lane.bx - lane.ax) * car.t;
      const z = lane.az + (lane.bz - lane.az) * car.t;
      scratchDir.set(lane.bx - lane.ax, 0, lane.bz - lane.az);
      if (scratchDir.lengthSq() < 1e-6) scratchDir.set(1, 0, 0);
      scratchDir.normalize();
      scratchQuat.setFromUnitVectors(axisX, scratchDir);
      scratchPos.set(x, 0.4, z);
      scratchMatrix.compose(scratchPos, scratchQuat, scratchScale);
      scratchMatrix.toArray(matrices, i * 16);
    }
  };

  const applyHeadway = () => {
    for (let i = 0; i < cars.length; i++) {
      const a = cars[i];
      if (!a) continue;
      for (let j = i + 1; j < cars.length; j++) {
        const b = cars[j];
        if (b?.edgeId !== a.edgeId) continue;
        if (laneGap(a.t, b.t) >= HEADWAY) continue;
        if (a.speed >= b.speed) b.t = wrap01(a.t - HEADWAY);
        else a.t = wrap01(b.t - HEADWAY);
      }
    }
  };

  writeMatrices();

  return {
    cars,
    matrices,
    step(dt: number) {
      for (const car of cars) {
        car.t = wrap01(car.t + car.speed * dt);
      }
      applyHeadway();
      writeMatrices();
    },
  };
}
