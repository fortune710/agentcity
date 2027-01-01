export type AnimationKind = "extinguish" | "growth" | "flag" | "test";

export interface AnimationStep {
  kind: AnimationKind;
  durationMs: number;
}

export interface SequencedAnimation extends AnimationStep {
  sequence: number;
}

export interface ActiveAnimation extends SequencedAnimation {
  progress: number;
}

export interface CompletedAnimation {
  buildingId: string;
  sequence: number;
  kind: AnimationKind;
}

interface PendingAnimation extends SequencedAnimation {
  elapsedMs: number;
}

/** Most steps one building may hold; older unstarted ones are dropped past this. */
const MAX_DEPTH = 8;

/** A deterministic per-building FIFO. Call advance with elapsed time from the render clock. */
export function createAnimationQueue() {
  const queues = new Map<string, PendingAnimation[]>();
  const latest = new Map<string, number>();
  // Below zero so a freshly restarted server's sequence 0 is still accepted.
  let snapshotSequence = -1;

  /** `before` places the steps ahead of the first unstarted step of that kind. */
  function enqueueBatch(
    buildingId: string,
    sequence: number,
    steps: AnimationStep[],
    before?: AnimationKind,
  ): boolean {
    if (
      !buildingId ||
      !Number.isSafeInteger(sequence) ||
      sequence <= snapshotSequence ||
      sequence <= (latest.get(buildingId) ?? snapshotSequence) ||
      steps.length === 0 ||
      steps.some((step) => !Number.isFinite(step.durationMs) || step.durationMs <= 0)
    ) {
      return false;
    }
    const current = queues.get(buildingId) ?? [];
    const at = current.findIndex((step) => step.kind === before && step.elapsedMs === 0);
    current.splice(
      at < 0 ? current.length : at,
      0,
      ...steps.map((step) => ({ ...step, sequence, elapsedMs: 0 })),
    );
    if (current.length > MAX_DEPTH) current.splice(1, current.length - MAX_DEPTH);
    queues.set(buildingId, current);
    latest.set(buildingId, sequence);
    return true;
  }

  return {
    enqueue(buildingId: string, step: SequencedAnimation): boolean {
      return enqueueBatch(buildingId, step.sequence, [step]);
    },
    enqueueBatch,
    hasWork(): boolean {
      return queues.size > 0;
    },
    active(buildingId: string): ActiveAnimation | undefined {
      const step = queues.get(buildingId)?.[0];
      if (!step) return undefined;
      return {
        sequence: step.sequence,
        kind: step.kind,
        durationMs: step.durationMs,
        progress: step.elapsedMs / step.durationMs,
      };
    },
    pending(buildingId: string): readonly SequencedAnimation[] {
      return queues.get(buildingId) ?? [];
    },
    advance(elapsedMs: number): CompletedAnimation[] {
      const completed: CompletedAnimation[] = [];
      if (!Number.isFinite(elapsedMs) || elapsedMs <= 0) return completed;
      for (const [id, queue] of queues) {
        let remaining = elapsedMs;
        while (remaining > 0 && queue.length > 0) {
          const step = queue[0];
          if (!step) break;
          const consumed = Math.min(remaining, step.durationMs - step.elapsedMs);
          step.elapsedMs += consumed;
          remaining -= consumed;
          if (step.elapsedMs >= step.durationMs) {
            completed.push({ buildingId: id, sequence: step.sequence, kind: step.kind });
            queue.shift();
          }
        }
        if (queue.length === 0) queues.delete(id);
      }
      return completed;
    },
    reconcile(sequence: number): void {
      if (!Number.isSafeInteger(sequence) || sequence <= snapshotSequence) return;
      snapshotSequence = sequence;
      for (const [id, queue] of queues) {
        const remaining = queue.filter((step) => step.sequence > sequence);
        if (remaining.length) queues.set(id, remaining);
        else queues.delete(id);
      }
      for (const [id, last] of latest) {
        if (last <= sequence) latest.delete(id);
      }
    },
    preserveForSnapshot(sequence: number, buildingIds: ReadonlySet<string>): void {
      if (!Number.isSafeInteger(sequence) || sequence <= snapshotSequence) return;
      snapshotSequence = sequence;
      for (const id of queues.keys()) {
        if (!buildingIds.has(id)) queues.delete(id);
      }
      for (const [id, last] of latest) {
        if (!buildingIds.has(id) || last <= sequence) latest.delete(id);
      }
    },
    /** After a reconnect: server sequences may restart, and only growth is still meaningful. */
    rebase(): void {
      for (const [id, queue] of queues) {
        const growth = queue.filter((step) => step.kind === "growth");
        if (growth.length) queues.set(id, growth);
        else queues.delete(id);
      }
      latest.clear();
      snapshotSequence = -1;
    },
    reset(): void {
      queues.clear();
      latest.clear();
      snapshotSequence = -1;
    },
  };
}
