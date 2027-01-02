import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { FakeSocket } from "../test/fakeSocket";
import { createPresenceStore } from "./presenceStore";

const URL = "ws://city.test/v1/cities/cty_1/ws";

const state = (sessionId: string, username: string, more: object = {}) => ({
  type: "presence.state",
  sessionId,
  userId: `usr_${username}`,
  username,
  avatarUrl: `https://avatars.test/${username}`,
  ...more,
});

function connected(self = "octocat") {
  const store = createPresenceStore(URL, self, FakeSocket as unknown as typeof WebSocket);
  store.connect();
  FakeSocket.last.open();
  return store;
}

const names = (store: ReturnType<typeof createPresenceStore>) =>
  store.getSnapshot().map((teammate) => teammate.username);

beforeEach(() => {
  vi.useFakeTimers();
  FakeSocket.all = [];
});

afterEach(() => {
  vi.useRealTimers();
});

describe("presenceStore", () => {
  it("follows teammates as they join, move, look at buildings and leave", () => {
    const store = connected();
    const heard = vi.fn();
    const stop = store.subscribe(heard);
    const socket = FakeSocket.last;
    expect(socket.url).toBe(URL);

    socket.receive(state("s1", "hubot"));
    socket.receive(state("s2", "mona"));
    expect(names(store)).toEqual(["hubot", "mona"]);
    expect(store.getSnapshot()[0]).toMatchObject({ pos: null, focusedBuildingId: null });

    socket.receive(state("s1", "hubot", { pos: { x: 3, z: -2 }, focusedBuildingId: "b_1" }));
    expect(store.getSnapshot()[0]).toMatchObject({
      pos: { x: 3, z: -2 },
      focusedBuildingId: "b_1",
      avatarUrl: "https://avatars.test/hubot",
    });

    const calls = heard.mock.calls.length;
    const before = store.getSnapshot();
    socket.receive(state("s1", "hubot", { pos: { x: 3, z: -2 }, focusedBuildingId: "b_1" }));
    expect(heard).toHaveBeenCalledTimes(calls);
    expect(store.getSnapshot()).toBe(before);

    socket.receive({ type: "presence.leave", sessionId: "s1" });
    expect(names(store)).toEqual(["mona"]);
    stop();
    socket.receive({ type: "presence.leave", sessionId: "s2" });
    expect(heard).toHaveBeenCalledTimes(calls + 1);
  });

  it("does not show a user themselves, and passes over what it cannot read", () => {
    const store = connected();
    const socket = FakeSocket.last;
    socket.receive(state("s9", "octocat"));
    socket.receive("{not json");
    socket.receive(null);
    socket.receive({ type: "presence.state", sessionId: 4 });
    socket.receive({ type: "something.new", sessionId: "s1" });
    socket.receive({ type: "presence.leave", sessionId: "unknown" });
    expect(names(store)).toEqual([]);
    socket.receive(state("s1", "hubot", { pos: { x: "far" } }));
    expect(store.getSnapshot()[0]?.pos).toBeNull();
  });

  it("forgets a teammate who has not been heard from for two heartbeats", () => {
    const store = connected();
    FakeSocket.last.receive(state("s1", "hubot"));
    FakeSocket.last.receive(state("s2", "mona"));
    for (let i = 0; i < 4; i++) {
      vi.advanceTimersByTime(10_000);
      FakeSocket.last.receive(state("s2", "mona"));
    }
    expect(names(store)).toEqual(["mona"]);
  });

  it("sends where the user is at most ten times a second, ending with the latest", () => {
    const store = connected();
    const socket = FakeSocket.last;
    for (let x = 1; x <= 50; x++) {
      store.move({ pos: { x, z: 0 } });
      vi.advanceTimersByTime(10);
    }
    vi.advanceTimersByTime(200);
    expect(socket.sent.length).toBeGreaterThan(3);
    expect(socket.sent.length).toBeLessThanOrEqual(7); // half a second and the last word
    expect(socket.sent.at(-1)).toEqual({ type: "presence.update", pos: { x: 50, z: 0 } });

    const count = socket.sent.length;
    store.move({ pos: { x: 50, z: 0 } });
    vi.advanceTimersByTime(500);
    expect(socket.sent).toHaveLength(count);

    store.move({ focusedBuildingId: "b_2" });
    expect(socket.sent.at(-1)).toEqual({
      type: "presence.update",
      pos: { x: 50, z: 0 },
      focusedBuildingId: "b_2",
    });
    vi.advanceTimersByTime(500);
    store.move({ focusedBuildingId: null });
    expect(socket.sent.at(-1)).toEqual({ type: "presence.update", pos: { x: 50, z: 0 } });
  });

  it("reconnects after a drop, forgetting everyone and saying again where it is", () => {
    const store = connected();
    FakeSocket.last.receive(state("s1", "hubot"));
    store.move({ pos: { x: 1, z: 2 } });
    FakeSocket.last.close(1006);
    expect(names(store)).toEqual([]);
    store.move({ pos: { x: 5, z: 5 } }); // while there is nobody to tell

    vi.advanceTimersByTime(1000);
    expect(FakeSocket.all).toHaveLength(2);
    FakeSocket.last.close(1006);
    vi.advanceTimersByTime(1000);
    expect(FakeSocket.all).toHaveLength(2); // backing off
    vi.advanceTimersByTime(1000);
    expect(FakeSocket.all).toHaveLength(3);
    FakeSocket.last.open();
    expect(FakeSocket.last.sent).toEqual([{ type: "presence.update", pos: { x: 5, z: 5 } }]);
  });

  it("keeps backing off while the server takes connections only to drop them", () => {
    connected();
    for (const wait of [1_000, 2_000, 5_000]) {
      const count = FakeSocket.all.length;
      FakeSocket.last.close(1013);
      vi.advanceTimersByTime(wait - 1);
      expect(FakeSocket.all).toHaveLength(count);
      vi.advanceTimersByTime(1);
      expect(FakeSocket.all).toHaveLength(count + 1);
      FakeSocket.last.open();
    }
    vi.advanceTimersByTime(10_000); // a connection that holds starts the count again
    const count = FakeSocket.all.length;
    FakeSocket.last.close(1006);
    vi.advanceTimersByTime(1_000);
    expect(FakeSocket.all).toHaveLength(count + 1);
  });

  // The page must then stop showing a city this user may no longer see.
  it("says when the server ends this user's access, and not otherwise", () => {
    const ended = vi.fn();
    const Socket = FakeSocket as unknown as typeof WebSocket;
    const store = createPresenceStore(URL, "octocat", Socket, ended);
    store.connect();
    FakeSocket.last.open();
    FakeSocket.last.close(1006);
    expect(ended).not.toHaveBeenCalled();
    vi.advanceTimersByTime(1_000);
    FakeSocket.last.open();
    FakeSocket.last.close(1008);
    expect(ended).toHaveBeenCalledOnce();
    store.close();
  });

  it("stays away when access has ended or the page has closed it", () => {
    const store = connected();
    FakeSocket.last.close(1008);
    vi.advanceTimersByTime(60_000);
    expect(FakeSocket.all).toHaveLength(1);

    store.connect(); // as React does when it runs an effect again
    FakeSocket.last.open();
    FakeSocket.last.receive(state("s1", "hubot"));
    store.close();
    expect(names(store)).toEqual([]);
    expect(FakeSocket.last.readyState).toBe(3);
    vi.advanceTimersByTime(60_000);
    expect(FakeSocket.all).toHaveLength(2);
    expect(vi.getTimerCount()).toBe(0);
  });
});
