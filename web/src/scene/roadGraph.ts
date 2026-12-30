export type Vec2 = { x: number; z: number };

export type RoadNode = { id: string; pos: Vec2 };
export type RoadEdge = { id: string; from: string; to: string; arterial: boolean };

export type DistrictBounds = { id: string; x: number; z: number; w: number; d: number };

export type RoadGraph = {
  nodes: RoadNode[];
  edges: RoadEdge[];
};

/** Deterministic road network from district bounds + roadWidth. */
export function buildRoadGraph(districts: DistrictBounds[], roadWidth: number): RoadGraph {
  const nodes: RoadNode[] = [];
  const edges: RoadEdge[] = [];
  const sorted = [...districts].sort((a, b) => a.id.localeCompare(b.id));

  for (const d of sorted) {
    const pad = Math.max(1, roadWidth);
    const corners: Vec2[] = [
      { x: d.x - pad, z: d.z - pad },
      { x: d.x + d.w + pad, z: d.z - pad },
      { x: d.x + d.w + pad, z: d.z + d.d + pad },
      { x: d.x - pad, z: d.z + d.d + pad },
    ];
    const ids = corners.map((_, i) => `${d.id}_c${i}`);
    for (let i = 0; i < 4; i++) {
      nodes.push({ id: ids[i], pos: corners[i] });
      edges.push({
        id: `${d.id}_e${i}`,
        from: ids[i],
        to: ids[(i + 1) % 4],
        arterial: true,
      });
    }
  }

  // Connect neighboring districts with arterials
  for (let i = 0; i < sorted.length; i++) {
    for (let j = i + 1; j < sorted.length; j++) {
      const a = sorted[i];
      const b = sorted[j];
      const aCenter = { x: a.x + a.w / 2, z: a.z + a.d / 2 };
      const bCenter = { x: b.x + b.w / 2, z: b.z + b.d / 2 };
      const dx = aCenter.x - bCenter.x;
      const dz = aCenter.z - bCenter.z;
      if (Math.hypot(dx, dz) < Math.max(a.w, b.w) + Math.max(a.d, b.d) + roadWidth * 4) {
        const from = `${a.id}_c1`;
        const to = `${b.id}_c0`;
        edges.push({ id: `${a.id}_${b.id}`, from, to, arterial: true });
      }
    }
  }

  return { nodes, edges };
}

/** A* pathfinder over the road graph. */
export function findPath(graph: RoadGraph, fromId: string, toId: string): string[] | null {
  const nodeMap = new Map(graph.nodes.map((n) => [n.id, n]));
  if (!nodeMap.has(fromId) || !nodeMap.has(toId)) return null;

  const adj = new Map<string, string[]>();
  for (const e of graph.edges) {
    adj.set(e.from, [...(adj.get(e.from) ?? []), e.to]);
    adj.set(e.to, [...(adj.get(e.to) ?? []), e.from]);
  }

  const open = new Set([fromId]);
  const came = new Map<string, string>();
  const gScore = new Map<string, number>([[fromId, 0]]);
  const fScore = new Map<string, number>([[fromId, heuristic(nodeMap.get(fromId)!, nodeMap.get(toId)!)]]);

  while (open.size) {
    let current = "";
    let best = Infinity;
    for (const id of open) {
      const f = fScore.get(id) ?? Infinity;
      if (f < best) {
        best = f;
        current = id;
      }
    }
    if (current === toId) return reconstruct(came, current);
    open.delete(current);
    for (const neighbor of adj.get(current) ?? []) {
      const tentative =
        (gScore.get(current) ?? Infinity) +
        dist(nodeMap.get(current)!, nodeMap.get(neighbor)!);
      if (tentative < (gScore.get(neighbor) ?? Infinity)) {
        came.set(neighbor, current);
        gScore.set(neighbor, tentative);
        fScore.set(neighbor, tentative + heuristic(nodeMap.get(neighbor)!, nodeMap.get(toId)!));
        open.add(neighbor);
      }
    }
  }
  return null;
}

function heuristic(a: RoadNode, b: RoadNode): number {
  return dist(a, b);
}

function dist(a: RoadNode, b: RoadNode): number {
  return Math.hypot(a.pos.x - b.pos.x, a.pos.z - b.pos.z);
}

function reconstruct(came: Map<string, string>, current: string): string[] {
  const path = [current];
  while (came.has(current)) {
    current = came.get(current)!;
    path.unshift(current);
  }
  return path;
}
