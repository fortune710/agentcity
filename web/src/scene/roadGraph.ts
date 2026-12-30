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

  const nodeMap = new Map(nodes.map((n) => [n.id, n]));
  const connected = new Set<string>();

  const connect = (a: DistrictBounds, b: DistrictBounds) => {
    const key = districtPairKey(a.id, b.id);
    if (connected.has(key)) return;
    const [from, to] = facingCorners(a, b, nodeMap);
    edges.push({ id: key, from, to, arterial: true });
    connected.add(key);
  };

  // Connect neighboring districts with arterials
  for (let i = 0; i < sorted.length; i++) {
    for (let j = i + 1; j < sorted.length; j++) {
      const a = sorted[i];
      const b = sorted[j];
      const aCenter = districtCenter(a);
      const bCenter = districtCenter(b);
      const dx = aCenter.x - bCenter.x;
      const dz = aCenter.z - bCenter.z;
      if (Math.hypot(dx, dz) < Math.max(a.w, b.w) + Math.max(a.d, b.d) + roadWidth * 4) {
        connect(a, b);
      }
    }
  }

  // Join any remaining disconnected components so every district pair has a route.
  while (sorted.length > 1) {
    const components = districtComponents(sorted, edges);
    if (components.length <= 1) break;
    let best: { a: DistrictBounds; b: DistrictBounds; dist: number } | null = null;
    for (let i = 0; i < components.length; i++) {
      for (let j = i + 1; j < components.length; j++) {
        for (const a of components[i]) {
          for (const b of components[j]) {
            const dist = Math.hypot(
              districtCenter(a).x - districtCenter(b).x,
              districtCenter(a).z - districtCenter(b).z,
            );
            if (
              !best ||
              dist < best.dist ||
              (dist === best.dist && districtPairKey(a.id, b.id) < districtPairKey(best.a.id, best.b.id))
            ) {
              best = { a, b, dist };
            }
          }
        }
      }
    }
    if (!best) break;
    connect(best.a, best.b);
  }

  return { nodes, edges };
}

function districtCenter(d: DistrictBounds): Vec2 {
  return { x: d.x + d.w / 2, z: d.z + d.d / 2 };
}

function districtPairKey(a: string, b: string): string {
  return a < b ? `${a}_${b}` : `${b}_${a}`;
}

function facingCorners(
  a: DistrictBounds,
  b: DistrictBounds,
  nodeMap: Map<string, RoadNode>,
): [string, string] {
  const ac = districtCenter(a);
  const bc = districtCenter(b);
  const dx = bc.x - ac.x;
  const dz = bc.z - ac.z;
  let pairs: [string, string][];
  if (Math.abs(dx) >= Math.abs(dz)) {
    pairs =
      dx >= 0
        ? [
            [`${a.id}_c1`, `${b.id}_c0`],
            [`${a.id}_c2`, `${b.id}_c3`],
          ]
        : [
            [`${a.id}_c0`, `${b.id}_c1`],
            [`${a.id}_c3`, `${b.id}_c2`],
          ];
  } else {
    pairs =
      dz >= 0
        ? [
            [`${a.id}_c3`, `${b.id}_c0`],
            [`${a.id}_c2`, `${b.id}_c1`],
          ]
        : [
            [`${a.id}_c0`, `${b.id}_c3`],
            [`${a.id}_c1`, `${b.id}_c2`],
          ];
  }
  let best = pairs[0];
  let bestDist = Infinity;
  for (const pair of pairs) {
    const from = nodeMap.get(pair[0])!;
    const to = nodeMap.get(pair[1])!;
    const dist = Math.hypot(from.pos.x - to.pos.x, from.pos.z - to.pos.z);
    if (dist < bestDist) {
      best = pair;
      bestDist = dist;
    }
  }
  return best;
}

function districtComponents(districts: DistrictBounds[], edges: RoadEdge[]): DistrictBounds[][] {
  const parent = new Map<string, string>();
  const find = (id: string): string => {
    const p = parent.get(id) ?? id;
    if (p !== id) {
      const root = find(p);
      parent.set(id, root);
      return root;
    }
    return id;
  };
  const union = (a: string, b: string) => {
    const ra = find(a);
    const rb = find(b);
    if (ra !== rb) parent.set(ra, rb);
  };
  for (const d of districts) parent.set(d.id, d.id);
  for (const e of edges) {
    const a = e.from.replace(/_c\d+$/, "");
    const b = e.to.replace(/_c\d+$/, "");
    if (parent.has(a) && parent.has(b)) union(a, b);
  }
  const groups = new Map<string, DistrictBounds[]>();
  for (const d of districts) {
    const root = find(d.id);
    const list = groups.get(root) ?? [];
    list.push(d);
    groups.set(root, list);
  }
  return [...groups.values()];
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
