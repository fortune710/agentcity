import { createAnimationQueue } from "./animQueue";
import type { BuildingTestState } from "./wsStore";

const EXTINGUISH_MS = 1000;
const FLAG_MS = 500;

/** Sequences test-result visuals without delaying authoritative test state. */
export function createTestAnimationController() {
  const queue = createAnimationQueue();
  const targets = new Map<string, Map<number, BuildingTestState>>();
  const settled = new Map<string, BuildingTestState>();

  function target(id: string, sequence: number): BuildingTestState | undefined {
    return targets.get(id)?.get(sequence);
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
    snapshot(sequence: number, buildingIds: string[]): void {
      const present = new Set(buildingIds);
      queue.preserveForSnapshot(sequence, present);
      for (const id of targets.keys()) {
        if (!present.has(id)) targets.delete(id);
      }
      for (const id of settled.keys()) if (!present.has(id)) settled.delete(id);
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
      const completed = queue.advance(elapsedMs);
      for (const done of completed) {
        if (done.kind === "extinguish" || done.kind === "growth") continue;
        const state = target(done.buildingId, done.sequence);
        if (state) {
          settled.set(
            done.buildingId,
            done.kind === "flag" ? { ...state, previous: "pass" } : state,
          );
          const entries = targets.get(done.buildingId);
          entries?.delete(done.sequence);
          if (entries?.size === 0) targets.delete(done.buildingId);
        }
      }
      return completed.length > 0;
    },
    overrides(): Record<string, BuildingTestState> {
      const out: Record<string, BuildingTestState> = Object.fromEntries(settled);
      for (const [id] of targets) {
        const active = queue.active(id);
        if (!active) continue;
        const state = target(id, active.sequence);
        if (state) out[id] = active.kind === "flag" ? { ...state, previous: "pass" } : state;
      }
      return out;
    },
    hasWork(): boolean {
      return queue.hasWork();
    },
    reset(): void {
      queue.reset();
      targets.clear();
      settled.clear();
    },
  };
}
