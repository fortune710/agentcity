import { OrthographicCamera } from "three";
import { describe, expect, it } from "vitest";
import type { Teammate } from "../state/presenceStore";
import { groundPoint, placeTeammates, teammateColor, teammateLabel } from "./teammateAvatars";
import { buildCitySceneModel, DEMO_CITY_SNAPSHOT } from "./webgl2/sceneModel";

const model = buildCitySceneModel(DEMO_CITY_SNAPSHOT);
const building = model.buildings[0];
if (!building) throw new Error("the demo city has buildings");

const teammate = (username: string, more: Partial<Teammate> = {}): Teammate => ({
  sessionId: `s_${username}`,
  userId: `usr_${username}`,
  username,
  avatarUrl: "",
  pos: null,
  focusedBuildingId: null,
  ...more,
});

describe("placeTeammates", () => {
  it("puts a teammate where they point, and marks the building they look at", () => {
    const [placed] = placeTeammates(model, [
      teammate("hubot", { pos: { x: 3, z: -4 }, focusedBuildingId: building.id }),
    ]);
    expect(placed).toMatchObject({ sessionId: "s_hubot", username: "hubot", x: 3, z: -4 });
    expect(placed?.focus).toEqual({
      x: building.x + building.w / 2,
      y: building.height,
      z: building.z + building.d / 2,
      size: Math.max(building.w, building.d),
    });
  });

  it("puts a teammate who is not pointing above the building they look at", () => {
    const [placed] = placeTeammates(model, [teammate("hubot", { focusedBuildingId: building.id })]);
    expect(placed?.x).toBe(building.x + building.w / 2);
    expect(placed?.y).toBeGreaterThan(building.height);
  });

  it("draws nobody who is nowhere, and no mark for a building it does not have", () => {
    const placed = placeTeammates(model, [
      teammate("mona"),
      teammate("gone", { focusedBuildingId: "b_unknown" }),
      teammate("hubot", { pos: { x: 1, z: 1 }, focusedBuildingId: "b_unknown" }),
    ]);
    expect(placed.map((p) => p.username)).toEqual(["hubot"]);
    expect(placed[0]?.focus).toBeNull();
  });

  it("stacks teammates who are at the same spot", () => {
    const pos = { x: 2, z: 2 };
    const placed = placeTeammates(model, [teammate("a", { pos }), teammate("b", { pos })]);
    expect(placed[1]?.y).toBeGreaterThan((placed[0]?.y ?? 0) + 1);
  });
});

describe("a teammate's looks", () => {
  it("keeps one colour per name", () => {
    expect(teammateColor("hubot")).toBe(teammateColor("hubot"));
    expect(new Set(["hubot", "octocat", "mona"].map(teammateColor)).size).toBeGreaterThan(1);
  });

  it("cuts a very long name short", () => {
    expect(teammateLabel("hubot")).toBe("hubot");
    expect(teammateLabel("a-very-long-github-login-indeed")).toHaveLength(16);
  });
});

describe("groundPoint", () => {
  const rect = { left: 10, top: 20, width: 200, height: 100 };

  it("is the place on the ground under the pointer", () => {
    const camera = new OrthographicCamera(-10, 10, 5, -5, 0.1, 100);
    camera.position.set(4, 20, 6);
    camera.lookAt(4, 0, 6);
    camera.updateMatrixWorld();
    const middle = groundPoint({ clientX: 110, clientY: 70 }, rect, camera);
    expect(middle?.x).toBeCloseTo(4);
    expect(middle?.z).toBeCloseTo(6);
    const right = groundPoint({ clientX: 210, clientY: 70 }, rect, camera);
    expect(right?.x).toBeCloseTo(14);
  });

  it("is nothing when the pointer looks past the ground or the canvas has no size", () => {
    const level = new OrthographicCamera(-10, 10, 5, -5, 0.1, 100);
    level.position.set(0, 5, 10);
    level.updateMatrixWorld();
    expect(groundPoint({ clientX: 110, clientY: 70 }, rect, level)).toBeNull();
    expect(groundPoint({ clientX: 0, clientY: 0 }, { ...rect, width: 0 }, level)).toBeNull();
  });
});
