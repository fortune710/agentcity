import { createAnimationQueue } from "./animQueue";
import { createCrewController, type CrewLog, type Truck } from "./crewController";
import type { BuildingTestState, SnapshotBuilding } from "./wsStore";

const EXTINGUISH_MS = 1000;
const FLAG_MS = 500;
const GROWTH_MS = 900;
const CRANE_MS = 400;
/** Keeps the crane visible when an edit starts and ends within a few frames. */
const CRANE_LINGER_MS = 1200;

export interface BuildingShape {
  loc: number;
  tier: string;
}

export interface Growth {
  from: BuildingShape;
  to: BuildingShape;
  progress: number;
}

export interface Construction {
  /** Building id to how far its crane is raised, 0 to 1. */
  cranes: Record<string, number>;
  growth: Record<string, Growth>;
  trucks: Truck[];
}

export type AnimQueueLog = (
  event: "anim_queue.coalesced" | "anim_queue.reconciled",
  fields: { building_id: string; queue_depth: number; snapshot_seq: number },
) => void;

interface Crane {
  sessions: Set<string>;
  level: number;
  lingerMs: number;
}

/** Sequences building visuals without delaying authoritative state. */
export function createBuildingAnimationController(
  onLog: AnimQueueLog = () => undefined,
  onCrewLog?: CrewLog,
) {
  const queue = createAnimationQueue();
  const crews = createCrewController(onCrewLog);
  const targets = new Map<string, Map<number, BuildingTestState>>();
  const settled = new Map<string, BuildingTestState>();
  const shapes = new Map<string, BuildingShape>();
  // One entry per queued growth step, in queue order.
  const growths = new Map<string, Omit<Growth, "progress">[]>();
  const cranes = new Map<string, Crane>();
  let snapshotSeq = 0;

  function log(event: Parameters<AnimQueueLog>[0], id: string): void {
    onLog(event, {
      building_id: id,
      queue_depth: queue.pending(id).length,
      snapshot_seq: snapshotSeq,
    });
  }

  function reshape(id: string, sequence: number, to: BuildingShape): boolean {
    const from = shapes.get(id);
    shapes.set(id, to);
    if (!from || (from.loc === to.loc && from.tier === to.tier)) return false;
    const list = growths.get(id) ?? [];
    const last = list.at(-1);
    const head = queue.active(id);
    const lastStarted = list.length === 1 && head?.kind === "growth" && head.progress > 0;
    if (last && !lastStarted) {
      last.to = to;
      log("anim_queue.coalesced", id);
      return true;
    }
    const step = { kind: "growth" as const, durationMs: GROWTH_MS };
    if (!queue.enqueueBatch(id, sequence, [step], "flag")) return false;
    growths.set(id, [...list, { from, to }]);
    return true;
  }

  function release(id: string, session: string): void {
    const crane = cranes.get(id);
    if (crane?.sessions.delete(session) && crane.sessions.size === 0) {
      crane.lingerMs = CRANE_LINGER_MS;
    }
  }

  function advanceCranes(elapsedMs: number): void {
    for (const [id, crane] of cranes) {
      // Held up by a session or the linger, then lowered with whatever time is left.
      const held = crane.sessions.size > 0 ? elapsedMs : Math.min(crane.lingerMs, elapsedMs);
      if (crane.sessions.size === 0) crane.lingerMs -= held;
      crane.level = Math.min(1, crane.level + held / CRANE_MS) - (elapsedMs - held) / CRANE_MS;
      if (crane.level <= 0) cranes.delete(id);
    }
  }

  function craneMoving(): boolean {
    return [...cranes.values()].some((crane) => crane.level < 1 || crane.sessions.size === 0);
  }

  function completeTest(id: string, sequence: number, kind: "flag" | "test"): void {
    const entries = targets.get(id);
    const state = entries?.get(sequence);
    if (!entries || !state) return;
    settled.set(id, kind === "flag" ? { ...state, previous: "pass" } : state);
    for (const queued of entries.keys()) if (queued <= sequence) entries.delete(queued);
    if (entries.size === 0) targets.delete(id);
  }

  function clearConnectionState(): void {
    targets.clear();
    settled.clear();
    cranes.clear();
    crews.reset();
    snapshotSeq = 0;
  }

  return {
    restore(states: Record<string, BuildingTestState>, buildingIds: string[]): void {
      const present = new Set(buildingIds);
      for (const [id, state] of Object.entries(states)) {
        if (!present.has(id)) continue;
        settled.set(
          id,
          state.status === "pass" && !state.staleSinceEdit ? { ...state, previous: "pass" } : state,
        );
      }
    },
    snapshot(sequence: number, buildings: SnapshotBuilding[]): void {
      snapshotSeq = sequence;
      const present = new Set(buildings.map((building) => building.id));
      for (const map of [targets, settled, shapes, growths, cranes]) {
        for (const id of map.keys()) if (!present.has(id)) map.delete(id);
      }
      crews.retain(present);
      // Enqueue before advancing the queue's snapshot floor, which rejects this sequence after.
      for (const { id, loc = 0, tier } of buildings) {
        if (reshape(id, sequence, { loc, tier })) log("anim_queue.reconciled", id);
      }
      queue.preserveForSnapshot(sequence, present);
    },
    updated(id: string, sequence: number, shape: BuildingShape): void {
      reshape(id, sequence, shape);
    },
    agentIntent(id: string, session: string): void {
      if (!shapes.has(id)) return;
      const crane = cranes.get(id) ?? { sessions: new Set<string>(), level: 0, lingerMs: 0 };
      crane.sessions.add(session);
      cranes.set(id, crane);
      crews.dispatch(id, session);
    },
    agentEdited(id: string, session: string): void {
      release(id, session);
      crews.touch(session);
    },
    /** Any other sign of life from a session. */
    agentActive(session: string): void {
      crews.touch(session);
    },
    agentIdle(session: string): void {
      for (const id of cranes.keys()) release(id, session);
      crews.leave(session);
    },
    testResult(id: string, sequence: number, state: BuildingTestState): boolean {
      const transitions =
        state.status === "pass" && state.previous === "fail" && !state.staleSinceEdit
          ? [
              { kind: "extinguish" as const, durationMs: EXTINGUISH_MS },
              { kind: "flag" as const, durationMs: FLAG_MS },
            ]
          : [{ kind: "test" as const, durationMs: 1 }];
      if (!queue.enqueueBatch(id, sequence, transitions)) return false;
      const entries = targets.get(id) ?? new Map<number, BuildingTestState>();
      entries.set(sequence, { ...state });
      targets.set(id, entries);
      return true;
    },
    advance(elapsedMs: number): boolean {
      const cranesMoved = craneMoving();
      const growing = growths.size > 0;
      advanceCranes(elapsedMs);
      const trucksMoved = crews.advance(elapsedMs);
      const completed = queue.advance(elapsedMs);
      for (const { buildingId, sequence, kind } of completed) {
        if (kind === "growth") {
          const list = growths.get(buildingId);
          list?.shift();
          if (list?.length === 0) growths.delete(buildingId);
        } else if (kind !== "extinguish") {
          completeTest(buildingId, sequence, kind);
        }
      }
      return cranesMoved || growing || trucksMoved || completed.length > 0;
    },
    overrides(): Record<string, BuildingTestState> {
      const out: Record<string, BuildingTestState> = Object.fromEntries(settled);
      for (const [id, entries] of targets) {
        const step = queue.pending(id).find((pending) => pending.kind !== "growth");
        const state = step && entries.get(step.sequence);
        if (!state) continue;
        out[id] = queue.active(id)?.kind === "flag" ? { ...state, previous: "pass" } : state;
      }
      return out;
    },
    construction(): Construction {
      const out: Construction = { cranes: {}, growth: {}, trucks: crews.trucks() };
      for (const [id, crane] of cranes) out.cranes[id] = crane.level;
      for (const [id, [next]] of growths) {
        const head = queue.active(id);
        if (next) {
          out.growth[id] = { ...next, progress: head?.kind === "growth" ? head.progress : 0 };
        }
      }
      return out;
    },
    hasWork(): boolean {
      return craneMoving() || crews.hasWork() || queue.hasWork();
    },
    /** Same city, new socket: finish visible growth, drop what the server will not resend. */
    reconnect(): void {
      queue.rebase();
      clearConnectionState();
    },
    reset(): void {
      queue.reset();
      shapes.clear();
      growths.clear();
      clearConnectionState();
    },
  };
}
