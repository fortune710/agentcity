import { describe, expect, it, vi } from "vitest";
import { createCrewController, DRIVE_MS, STALE_MS } from "./crewController";

function crew() {
  const onLog = vi.fn();
  const controller = createCrewController(onLog);
  const truck = (session: string) => controller.trucks().find((t) => t.session === session);
  return { controller, onLog, truck };
}

describe("work truck dispatch", () => {
  it("drives a truck from the depot to the building", () => {
    const { controller, onLog, truck } = crew();
    controller.dispatch("a", "s1");
    expect(truck("s1")).toMatchObject({ from: null, to: "a", progress: 0, slot: 0 });
    expect(controller.advance(DRIVE_MS / 2)).toBe(true);
    expect(truck("s1")?.progress).toBeCloseTo(0.5);
    controller.advance(DRIVE_MS);
    expect(truck("s1")?.progress).toBe(1);
    expect(controller.advance(100)).toBe(false);
    expect(onLog).toHaveBeenCalledWith("work_truck.dispatched", {
      building_id: "a",
      agent_session_id: "s1",
      truck_count: 1,
    });
  });

  it("finishes the current leg before heading to the newest building", () => {
    const { controller, truck } = crew();
    controller.dispatch("a", "s1");
    controller.advance(DRIVE_MS / 2);
    controller.dispatch("b", "s1");
    controller.dispatch("c", "s1");
    expect(truck("s1")).toMatchObject({ to: "a" });
    controller.advance(DRIVE_MS / 2);
    expect(truck("s1")).toMatchObject({ from: "a", to: "c", progress: 0 });
  });

  it("drives home and disappears when the session goes idle", () => {
    const { controller, onLog, truck } = crew();
    controller.dispatch("a", "s1");
    controller.advance(DRIVE_MS);
    controller.leave("s1");
    expect(truck("s1")).toMatchObject({ from: "a", to: null, progress: 0 });
    controller.advance(DRIVE_MS);
    expect(controller.trucks()).toEqual([]);
    expect(controller.hasWork()).toBe(false);
    expect(onLog).toHaveBeenLastCalledWith("work_truck.departed", {
      building_id: "a",
      agent_session_id: "s1",
      truck_count: 1,
    });
  });

  it("arrives before leaving when idle lands mid-drive", () => {
    const { controller, truck } = crew();
    controller.dispatch("a", "s1");
    controller.leave("s1");
    controller.advance(DRIVE_MS);
    expect(truck("s1")).toMatchObject({ from: "a", to: null });
  });

  it("gives each session at a building its own stable parking slot", () => {
    const { controller, truck } = crew();
    for (const session of ["s1", "s2", "s3", "s4"]) controller.dispatch("a", session);
    controller.advance(DRIVE_MS);
    expect(controller.trucks().map((t) => t.slot)).toEqual([0, 1, 2, 3]);
    controller.leave("s2");
    expect(truck("s3")?.slot).toBe(2);
    expect(truck("s4")?.slot).toBe(1);
    expect(truck("s2")?.fromSlot).toBe(1);
  });

  it("sends home a session that has gone quiet without a stop hook", () => {
    const { controller, truck } = crew();
    controller.dispatch("a", "s1");
    controller.advance(DRIVE_MS);
    controller.advance(STALE_MS - DRIVE_MS - 1);
    controller.touch("s1");
    controller.advance(STALE_MS - 1);
    expect(truck("s1")?.to).toBe("a");
    controller.advance(1);
    expect(truck("s1")?.to).toBeNull();
  });
});
