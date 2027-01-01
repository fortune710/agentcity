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

/** A deterministic per-building FIFO. Call advance with elapsed time from the render clock. */
export function createAnimationQueue() {
  const queues = new Map<string, PendingAnimation[]>();
  const latest = new Map<string, number>();
  let snapshotSequence = 0;

  function enqueueBatch(buildingId: string, sequence: number, steps: AnimationStep[]): boolean {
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
    current.push(...steps.map((step) => ({ ...step, sequence, elapsedMs: 0 })));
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
    reset(): void {
      queues.clear();
      latest.clear();
      snapshotSequence = 0;
    },
  };
}
