import { describe, expect, it } from "vitest";
import { createTestAnimationController } from "./testAnimationController";

describe("test animation controller", () => {
  it("shows extinguish before the passing flag and retains the final state", () => {
    const controller = createTestAnimationController();
    controller.snapshot(1, ["a"]);
    controller.testResult("a", 2, { status: "pass", previous: "fail", staleSinceEdit: false });
    expect(controller.overrides().a?.previous).toBe("fail");
    controller.advance(1000);
    expect(controller.overrides().a?.previous).toBe("pass");
    controller.advance(500);
    expect(controller.overrides().a?.previous).toBe("pass");
    expect(controller.hasWork()).toBe(false);
  });

  it("keeps later results behind the current building animation", () => {
    const controller = createTestAnimationController();
    controller.snapshot(1, ["a"]);
    controller.testResult("a", 2, { status: "pass", previous: "fail", staleSinceEdit: false });
    controller.testResult("a", 3, { status: "fail", previous: "pass", staleSinceEdit: false });
    expect(controller.overrides().a?.status).toBe("pass");
    controller.advance(1500);
    expect(controller.overrides().a?.status).toBe("fail");
    controller.advance(1);
    expect(controller.overrides().a?.status).toBe("fail");
  });

  it("discards removed buildings on snapshot and accepts lower sequence after reset", () => {
    const controller = createTestAnimationController();
    controller.snapshot(10, ["a"]);
    controller.testResult("a", 11, { status: "pass", previous: "fail", staleSinceEdit: false });
    controller.snapshot(12, []);
    expect(controller.overrides().a).toBeUndefined();
    controller.reset();
    controller.snapshot(1, ["a"]);
    controller.testResult("a", 2, { status: "pass", previous: "fail", staleSinceEdit: false });
    expect(controller.overrides().a?.previous).toBe("fail");
  });

  it("does not interrupt a test transition when a city-only snapshot arrives", () => {
    const controller = createTestAnimationController();
    controller.snapshot(1, ["a"]);
    controller.testResult("a", 2, { status: "pass", previous: "fail", staleSinceEdit: false });
    controller.advance(500);
    controller.snapshot(3, ["a"]);
    expect(controller.overrides().a?.previous).toBe("fail");
    controller.advance(500);
    expect(controller.overrides().a?.previous).toBe("pass");
  });

  it("restores completed test visuals after a connection reset", () => {
    const controller = createTestAnimationController();
    controller.snapshot(1, ["a"]);
    controller.restore({ a: { status: "pass", previous: "fail", staleSinceEdit: false } }, ["a"]);
    expect(controller.overrides().a?.previous).toBe("pass");
    expect(controller.hasWork()).toBe(false);
  });
});
