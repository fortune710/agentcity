import { describe, expect, it, vi } from "vitest";
import { createBuildingAnimationController } from "./buildingAnimationController";

const house = (id: string, loc = 20) => ({ id, language: "go", tier: "house", loc });

describe("building animation controller: test results", () => {
  it("shows extinguish before the passing flag and retains the final state", () => {
    const controller = createBuildingAnimationController();
    controller.snapshot(1, [house("a")]);
    controller.testResult("a", 2, { status: "pass", previous: "fail", staleSinceEdit: false });
    expect(controller.overrides().a?.previous).toBe("fail");
    controller.advance(1000);
    expect(controller.overrides().a?.previous).toBe("pass");
    controller.advance(500);
    expect(controller.overrides().a?.previous).toBe("pass");
    expect(controller.hasWork()).toBe(false);
  });

  it("keeps later results behind the current building animation", () => {
    const controller = createBuildingAnimationController();
    controller.snapshot(1, [house("a")]);
    controller.testResult("a", 2, { status: "pass", previous: "fail", staleSinceEdit: false });
    controller.testResult("a", 3, { status: "fail", previous: "pass", staleSinceEdit: false });
    expect(controller.overrides().a?.status).toBe("pass");
    controller.advance(1500);
    expect(controller.overrides().a?.status).toBe("fail");
    controller.advance(1);
    expect(controller.overrides().a?.status).toBe("fail");
  });

  it("discards removed buildings on snapshot and accepts lower sequence after reset", () => {
    const controller = createBuildingAnimationController();
    controller.snapshot(10, [house("a")]);
    controller.testResult("a", 11, { status: "pass", previous: "fail", staleSinceEdit: false });
    controller.snapshot(12, []);
    expect(controller.overrides().a).toBeUndefined();
    controller.reset();
    controller.snapshot(1, [house("a")]);
    controller.testResult("a", 2, { status: "pass", previous: "fail", staleSinceEdit: false });
    expect(controller.overrides().a?.previous).toBe("fail");
  });

  it("does not interrupt a test transition when a city-only snapshot arrives", () => {
    const controller = createBuildingAnimationController();
    controller.snapshot(1, [house("a")]);
    controller.testResult("a", 2, { status: "pass", previous: "fail", staleSinceEdit: false });
    controller.advance(500);
    controller.snapshot(3, [house("a")]);
    expect(controller.overrides().a?.previous).toBe("fail");
    controller.advance(500);
    expect(controller.overrides().a?.previous).toBe("pass");
  });

  it("restores completed test visuals after a connection reset", () => {
    const controller = createBuildingAnimationController();
    controller.snapshot(1, [house("a")]);
    controller.restore({ a: { status: "pass", previous: "fail", staleSinceEdit: false } }, ["a"]);
    expect(controller.overrides().a?.previous).toBe("pass");
    expect(controller.hasWork()).toBe(false);
  });
});

const failThenPass = { status: "pass", previous: "fail", staleSinceEdit: false } as const;

describe("building animation controller: construction", () => {
  const start = (onLog = vi.fn()) => {
    const controller = createBuildingAnimationController(onLog);
    controller.snapshot(1, [house("a")]);
    return { controller, onLog };
  };

  it("raises one shared crane on intent and lowers it after the last session idles", () => {
    const { controller } = start();
    controller.agentIntent("a", "s1");
    controller.agentIntent("a", "s2");
    controller.advance(200);
    expect(controller.construction().cranes).toEqual({ a: 0.5 });
    controller.advance(200);

    controller.agentIdle("s1");
    expect(controller.construction().cranes).toEqual({ a: 1 });
    controller.advance(5000);
    controller.advance(5000);
    expect(controller.advance(1)).toBe(false);

    controller.agentIdle("s2");
    controller.advance(1200);
    expect(controller.construction().cranes).toEqual({ a: 1 });
    controller.advance(200);
    expect(controller.construction().cranes).toEqual({ a: 0.5 });
    controller.advance(200);
    expect(controller.construction().cranes).toEqual({});
    controller.advance(5000);
    expect(controller.construction().trucks).toEqual([]);
    expect(controller.hasWork()).toBe(false);
  });

  it("still shows the crane for an edit that finishes instantly", () => {
    const { controller } = start();
    controller.agentIntent("a", "s1");
    controller.agentEdited("a", "s1");
    controller.advance(400);
    expect(controller.construction().cranes).toEqual({ a: 1 });
  });

  it("keeps the crane up when a new intent arrives while it lingers", () => {
    const { controller } = start();
    controller.agentIntent("a", "s1");
    controller.advance(400);
    controller.agentIdle("s1");
    controller.advance(600);
    controller.agentIntent("a", "s2");
    controller.advance(10_000);
    expect(controller.construction().cranes).toEqual({ a: 1 });
  });

  it("plays extinguish, then floor growth, then the passing flag", () => {
    const { controller } = start();
    controller.testResult("a", 2, failThenPass);
    controller.updated("a", 3, { loc: 40, tier: "house" });
    expect(controller.construction().growth.a).toMatchObject({ progress: 0 });
    controller.advance(1000);
    controller.advance(450);
    expect(controller.construction().growth.a).toEqual({
      from: { loc: 20, tier: "house" },
      to: { loc: 40, tier: "house" },
      progress: 0.5,
    });
    expect(controller.overrides().a?.previous).toBe("fail");
    controller.advance(450);
    expect(controller.construction().growth).toEqual({});
    controller.advance(500);
    expect(controller.overrides().a?.previous).toBe("pass");
  });

  it("coalesces a burst of updates into one pending growth", () => {
    const { controller, onLog } = start();
    controller.updated("a", 2, { loc: 30, tier: "house" });
    controller.advance(450);
    for (let seq = 3; seq <= 7; seq++) {
      controller.updated("a", seq, { loc: 30 + seq * 10, tier: "house" });
    }
    controller.advance(450);
    expect(controller.construction().growth.a?.to.loc).toBe(100);
    controller.advance(900);
    expect(controller.hasWork()).toBe(false);
    expect(onLog).toHaveBeenCalledWith("anim_queue.coalesced", {
      building_id: "a",
      queue_depth: 2,
      snapshot_seq: 1,
    });
  });

  it("grows from a snapshot's new height once, ignoring the matching update", () => {
    const { controller, onLog } = start();
    controller.snapshot(2, [house("a", 60)]);
    controller.updated("a", 3, { loc: 60, tier: "house" });
    expect(controller.construction().growth.a?.from.loc).toBe(20);
    controller.advance(900);
    expect(controller.hasWork()).toBe(false);
    expect(onLog).toHaveBeenCalledWith("anim_queue.reconciled", {
      building_id: "a",
      queue_depth: 1,
      snapshot_seq: 2,
    });
  });

  it("keeps an active growth across a reconnect and drops cranes", () => {
    const { controller } = start();
    controller.agentIntent("a", "s1");
    controller.updated("a", 2, { loc: 40, tier: "house" });
    controller.advance(450);
    controller.reconnect();
    controller.snapshot(0, [house("a", 40)]);
    expect(controller.construction().cranes).toEqual({});
    expect(controller.construction().growth.a?.progress).toBe(0.5);
  });

  it("animates a change missed while disconnected", () => {
    const { controller } = start();
    controller.reconnect();
    controller.snapshot(0, [house("a", 80)]);
    expect(controller.construction().growth.a).toMatchObject({
      from: { loc: 20 },
      to: { loc: 80 },
    });
  });

  it("forgets shapes when the city changes", () => {
    const { controller } = start();
    controller.reset();
    controller.snapshot(1, [house("a", 80)]);
    expect(controller.construction().growth).toEqual({});
  });
});

describe("building animation controller: crews and test lamp", () => {
  function setup() {
    const onCrewLog = vi.fn();
    const controller = createBuildingAnimationController(undefined, onCrewLog);
    controller.snapshot(1, [house("a"), house("b")]);
    return {
      controller,
      events: () => onCrewLog.mock.calls.map(([event]) => event as string),
      view: () => controller.construction(),
    };
  }

  it("lists every session sharing a rig and keeps the last one while it lowers", () => {
    const { controller, events, view } = setup();
    controller.agentIntent("a", "s1");
    controller.agentIntent("a", "s2");
    controller.agentIntent("a", "s2");
    expect(view().sessions.a).toEqual(["s1", "s2"]);
    expect(events().filter((event) => event === "crew.deployed")).toHaveLength(2);
    controller.agentEdited("a", "s1");
    expect(view().sessions.a).toEqual(["s2"]);
    controller.agentEdited("a", "s2");
    expect(view().sessions.a).toEqual(["s2"]);
    controller.advance(5000);
    expect(view().sessions.a).toBeUndefined();
  });

  it("lights the roof of the building a testing session is working on", () => {
    const { controller, events, view } = setup();
    controller.agentIntent("a", "s1");
    controller.agentEdited("a", "s1");
    controller.advance(5000);
    controller.agentTesting("s1");
    expect(view().lamps).toEqual(["a"]);
    expect(events()).toContain("test_lamp.lit");
    controller.advance(7000);
    controller.agentTesting("s1");
    controller.advance(7000);
    expect(view().lamps).toEqual(["a"]);
    expect(controller.advance(1500)).toBe(true);
    expect(view().lamps).toEqual([]);
  });

  it("puts the lamp out when the session edits again or stops", () => {
    const { controller, view } = setup();
    controller.agentIntent("a", "s1");
    controller.agentTesting("s1");
    controller.agentIntent("b", "s1");
    expect(view().lamps).toEqual([]);
    controller.agentTesting("s1");
    expect(view().lamps).toEqual(["b"]);
    controller.agentIdle("s1");
    expect(view().lamps).toEqual([]);
  });

  it("puts only that session's lamp out for an edit to a file not scanned yet", () => {
    const { controller, view } = setup();
    const edits = [
      () => {
        controller.agentIntent("new-file", "s1");
      },
      () => {
        controller.agentEdited("new-file", "s1");
      },
    ];
    controller.agentIntent("a", "s1");
    controller.agentIntent("b", "s2");
    controller.agentTesting("s2");
    for (const edit of edits) {
      controller.agentTesting("s1");
      edit();
      expect(view().lamps).toEqual(["b"]);
    }
  });

  it("shows no lamp for a session with no building, or after a reconnect", () => {
    const { controller, view } = setup();
    controller.agentTesting("stranger");
    expect(view().lamps).toEqual([]);
    controller.agentIntent("a", "s1");
    controller.agentTesting("s1");
    controller.reconnect();
    expect(view().lamps).toEqual([]);
    expect(view().sessions).toEqual({});
  });
});

describe("building animation controller: work trucks", () => {
  function setup() {
    const onCrewLog = vi.fn();
    const controller = createBuildingAnimationController(undefined, onCrewLog);
    controller.snapshot(1, [house("a")]);
    return { controller, onCrewLog, trucks: () => controller.construction().trucks };
  }

  it("dispatches a truck on intent and sends it home when the session idles", () => {
    const { controller, onCrewLog, trucks } = setup();
    controller.agentIntent("a", "s1");
    expect(trucks()).toMatchObject([{ session: "s1", to: "a" }]);
    expect(controller.hasWork()).toBe(true);
    controller.advance(5000);
    controller.agentEdited("a", "s1");
    expect(trucks()).toMatchObject([{ to: "a", progress: 1 }]);
    controller.agentIdle("s1");
    expect(trucks()).toMatchObject([{ to: null }]);
    controller.advance(5000);
    expect(trucks()).toEqual([]);
    const truckEvents = onCrewLog.mock.calls.filter(([event]) =>
      String(event).startsWith("work_truck."),
    );
    expect(truckEvents).toHaveLength(2);
  });

  it("ignores intents for unknown buildings", () => {
    const { controller, trucks } = setup();
    controller.agentIntent("nope", "s1");
    expect(trucks()).toEqual([]);
  });

  it("removes trucks with their building, on reconnect and on reset", () => {
    const { controller, trucks } = setup();
    controller.agentIntent("a", "s1");
    controller.snapshot(2, []);
    expect(trucks()).toEqual([]);
    const clears = [
      () => {
        controller.reconnect();
      },
      () => {
        controller.reset();
      },
    ];
    for (const clear of clears) {
      controller.snapshot(1, [house("a")]);
      controller.agentIntent("a", "s1");
      clear();
      expect(trucks()).toEqual([]);
    }
  });
});
