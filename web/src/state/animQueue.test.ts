import { describe, expect, it } from "vitest";
import { createAnimationQueue } from "./animQueue";

describe("per-building animation queue", () => {
  it("plays a building's events in order while another building runs concurrently", () => {
    const queue = createAnimationQueue();
    queue.enqueue("a", { sequence: 2, kind: "extinguish", durationMs: 100 });
    queue.enqueue("a", { sequence: 3, kind: "growth", durationMs: 80 });
    queue.enqueue("a", { sequence: 4, kind: "flag", durationMs: 20 });
    queue.enqueue("b", { sequence: 5, kind: "growth", durationMs: 200 });
    expect(queue.active("a")?.kind).toBe("extinguish");
    expect(queue.active("b")?.kind).toBe("growth");
    queue.advance(100);
    expect(queue.active("a")?.kind).toBe("growth");
    expect(queue.active("b")?.progress).toBe(0.5);
    queue.advance(100);
    expect(queue.active("a")).toBeUndefined();
    expect(queue.active("b")).toBeUndefined();
  });

  it("discards duplicate and stale events and removes stale work on snapshot", () => {
    const queue = createAnimationQueue();
    queue.enqueue("a", { sequence: 2, kind: "extinguish", durationMs: 100 });
    queue.enqueue("a", { sequence: 3, kind: "growth", durationMs: 100 });
    queue.enqueue("a", { sequence: 3, kind: "flag", durationMs: 100 });
    queue.reconcile(2);
    expect(queue.active("a")?.kind).toBe("growth");
    expect(queue.enqueue("a", { sequence: 2, kind: "flag", durationMs: 10 })).toBe(false);
    queue.advance(100);
    expect(queue.active("a")).toBeUndefined();
  });

  it("uses elapsed remainder when advancing through multiple steps", () => {
    const queue = createAnimationQueue();
    queue.enqueue("a", { sequence: 1, kind: "growth", durationMs: 100 });
    queue.enqueue("a", { sequence: 2, kind: "flag", durationMs: 100 });
    queue.advance(150);
    expect(queue.active("a")).toMatchObject({ kind: "flag", progress: 0.5 });
  });

  it("keeps phases of a single event together and accepts new server epochs after reset", () => {
    const queue = createAnimationQueue();
    expect(
      queue.enqueueBatch("a", 20, [
        { kind: "extinguish", durationMs: 100 },
        { kind: "flag", durationMs: 100 },
      ]),
    ).toBe(true);
    queue.advance(100);
    expect(queue.active("a")?.kind).toBe("flag");
    queue.reconcile(20);
    expect(queue.active("a")).toBeUndefined();
    expect(queue.enqueue("a", { sequence: 1, kind: "growth", durationMs: 100 })).toBe(false);
    queue.reset();
    expect(queue.enqueue("a", { sequence: 1, kind: "growth", durationMs: 100 })).toBe(true);
  });

  it("reports completed phases so the renderer can commit their final state", () => {
    const queue = createAnimationQueue();
    queue.enqueueBatch("a", 1, [
      { kind: "extinguish", durationMs: 100 },
      { kind: "flag", durationMs: 100 },
    ]);
    queue.enqueue("b", { sequence: 2, kind: "growth", durationMs: 150 });
    const completed = queue.advance(150);
    expect(completed).toEqual([
      { buildingId: "a", sequence: 1, kind: "extinguish" },
      { buildingId: "b", sequence: 2, kind: "growth" },
    ]);
    expect(queue.active("a")?.progress).toBe(0.5);
  });
});
