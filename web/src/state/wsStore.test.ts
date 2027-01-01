import { afterEach, describe, expect, it, vi } from "vitest";
import { createWsStore, type WsEnvelope } from "./wsStore";

class FakeSocket {
  static instances: FakeSocket[] = [];
  url: string;
  readyState = 0;
  onopen: ((ev: Event) => void) | null = null;
  onmessage: ((ev: MessageEvent) => void) | null = null;
  onclose: ((ev: CloseEvent) => void) | null = null;
  sent: string[] = [];

  constructor(url: string) {
    this.url = url;
    FakeSocket.instances.push(this);
  }

  open() {
    this.readyState = 1;
    this.onopen?.(new Event("open"));
  }

  emit(env: WsEnvelope) {
    this.onmessage?.({ data: JSON.stringify(env) } as MessageEvent);
  }

  send(data: string) {
    this.sent.push(data);
  }

  close() {
    this.readyState = 3;
    this.onclose?.(new CloseEvent("close"));
  }
}

function latest(): FakeSocket {
  const sock = FakeSocket.instances.at(-1);
  if (!sock) throw new Error("no socket");
  return sock;
}

afterEach(() => {
  FakeSocket.instances = [];
  vi.useRealTimers();
});

describe("wsStore", () => {
  it("does not retain test or diff state when a snapshot changes cities", () => {
    const store = createWsStore({
      url: "ws://127.0.0.1:4747/ws",
      WebSocketImpl: FakeSocket as unknown as typeof WebSocket,
    });
    store.connect();
    latest().emit({ type: "city.snapshot", seq: 1, payload: { cityId: "city-a" } });
    latest().emit({ type: "building.test", seq: 2, payload: { buildingId: "a", status: "fail" } });
    latest().emit({ type: "diff.response", seq: 3, payload: { buildingId: "a", path: "a.go" } });
    latest().emit({ type: "city.snapshot", seq: 4, payload: { cityId: "city-b" } });
    expect(store.getState().tests).toEqual({});
    expect(store.getState().diff).toBeNull();
    store.disconnect();
  });
  it("notifies event listeners only for accepted frames and supports unsubscribe", () => {
    const store = createWsStore({
      url: "ws://127.0.0.1:4747/ws",
      WebSocketImpl: FakeSocket as unknown as typeof WebSocket,
    });
    const listener = vi.fn<(event: WsEnvelope) => void>();
    const unsubscribe = store.subscribeEvents(listener);
    store.connect();
    latest().emit({ type: "city.snapshot", seq: 1, payload: {} });
    latest().emit({ type: "building.updated", seq: 2, payload: { buildingId: "a", newLoc: 5 } });
    latest().emit({ type: "building.updated", seq: 2, payload: { buildingId: "a", newLoc: 9 } });
    expect(listener.mock.calls.map(([event]) => event.seq)).toEqual([1, 2]);
    unsubscribe();
    latest().emit({ type: "building.updated", seq: 3, payload: { buildingId: "a", newLoc: 10 } });
    expect(listener).toHaveBeenCalledTimes(2);
    store.disconnect();
  });
  it("ignores duplicate and out-of-order events after a newer event", () => {
    const store = createWsStore({
      url: "ws://127.0.0.1:4747/ws",
      WebSocketImpl: FakeSocket as unknown as typeof WebSocket,
    });
    store.connect();
    latest().emit({
      type: "city.snapshot",
      seq: 1,
      payload: { buildings: [{ id: "b_abc", language: "go", tier: "house", loc: 1 }] },
    });
    latest().emit({
      type: "building.updated",
      seq: 3,
      payload: { buildingId: "b_abc", newLoc: 3 },
    });
    latest().emit({
      type: "building.updated",
      seq: 2,
      payload: { buildingId: "b_abc", newLoc: 2 },
    });
    latest().emit({
      type: "building.updated",
      seq: 3,
      payload: { buildingId: "b_abc", newLoc: 4 },
    });
    latest().emit({ type: "city.snapshot", seq: 2, payload: { name: "stale" } });
    expect(store.getState().buildings[0]?.loc).toBe(3);
    expect(store.getState().lastSeq).toBe(3);
    store.disconnect();
  });

  it("accepts a lower sequence snapshot after the server restarts", () => {
    vi.useFakeTimers();
    const store = createWsStore({
      url: "ws://127.0.0.1:4747/ws",
      WebSocketImpl: FakeSocket as unknown as typeof WebSocket,
      reconnectMs: 25,
    });
    store.connect();
    latest().emit({ type: "city.snapshot", seq: 50, payload: { name: "before" } });
    latest().close();
    vi.advanceTimersByTime(25);
    latest().emit({ type: "city.snapshot", seq: 1, payload: { name: "after" } });
    expect(store.getState().cityName).toBe("after");
    expect(store.getState().lastSeq).toBe(1);
    store.disconnect();
  });
  it("hydrates city state from city.snapshot", () => {
    const store = createWsStore({
      url: "ws://127.0.0.1:4747/ws",
      WebSocketImpl: FakeSocket as unknown as typeof WebSocket,
    });
    store.connect();
    latest().open();
    latest().emit({
      type: "city.snapshot",
      seq: 4,
      snapshotSeq: 4,
      payload: {
        name: "demo",
        buildings: [{ id: "b_abc", language: "go", tier: "house", loc: 12 }],
      },
    });

    const state = store.getState();
    expect(state.connected).toBe(true);
    expect(state.snapshotSeq).toBe(4);
    expect(state.cityName).toBe("demo");
    expect(state.buildings).toEqual([{ id: "b_abc", language: "go", tier: "house", loc: 12 }]);
    store.disconnect();
  });

  it("drops events whose seq is less than or equal to snapshotSeq", () => {
    const store = createWsStore({
      url: "ws://127.0.0.1:4747/ws",
      WebSocketImpl: FakeSocket as unknown as typeof WebSocket,
    });
    store.connect();
    latest().open();
    latest().emit({
      type: "city.snapshot",
      seq: 10,
      snapshotSeq: 10,
      payload: {
        name: "demo",
        buildings: [{ id: "b_abc", language: "go", tier: "house", loc: 12 }],
      },
    });
    latest().emit({
      type: "building.updated",
      seq: 10,
      payload: { buildingId: "b_abc", newLoc: 99, language: "go", tier: "house" },
    });
    latest().emit({
      type: "building.updated",
      seq: 9,
      payload: { buildingId: "b_abc", newLoc: 50, language: "go", tier: "house" },
    });

    expect(store.getState().buildings[0]?.loc).toBe(12);
    store.disconnect();
  });

  it("applies building.updated events newer than snapshotSeq", () => {
    const store = createWsStore({
      url: "ws://127.0.0.1:4747/ws",
      WebSocketImpl: FakeSocket as unknown as typeof WebSocket,
    });
    store.connect();
    latest().open();
    latest().emit({
      type: "city.snapshot",
      seq: 1,
      snapshotSeq: 1,
      payload: {
        buildings: [{ id: "b_abc", language: "go", tier: "house", loc: 12 }],
      },
    });
    latest().emit({
      type: "building.updated",
      seq: 2,
      payload: {
        buildingId: "b_abc",
        newLoc: 180,
        language: "ts",
        tier: "midrise",
      },
    });

    expect(store.getState().buildings[0]).toMatchObject({
      loc: 180,
      language: "ts",
      tier: "midrise",
    });
    store.disconnect();
  });

  it("reconnects and reconciles from a fresh snapshot", () => {
    vi.useFakeTimers();
    const store = createWsStore({
      url: "ws://127.0.0.1:4747/ws",
      WebSocketImpl: FakeSocket as unknown as typeof WebSocket,
      reconnectMs: 25,
    });
    store.connect();
    latest().open();
    latest().emit({
      type: "city.snapshot",
      seq: 1,
      snapshotSeq: 1,
      payload: {
        buildings: [{ id: "b_abc", language: "go", tier: "house", loc: 12 }],
      },
    });

    latest().close();
    expect(store.getState().connected).toBe(false);

    vi.advanceTimersByTime(25);
    expect(FakeSocket.instances).toHaveLength(2);
    latest().open();
    latest().emit({
      type: "city.snapshot",
      seq: 20,
      snapshotSeq: 20,
      payload: {
        buildings: [{ id: "b_abc", language: "go", tier: "midrise", loc: 200 }],
      },
    });
    latest().emit({
      type: "building.updated",
      seq: 19,
      payload: { buildingId: "b_abc", newLoc: 1, language: "py", tier: "house" },
    });

    const state = store.getState();
    expect(state.connected).toBe(true);
    expect(state.snapshotSeq).toBe(20);
    expect(state.buildings[0]).toMatchObject({
      loc: 200,
      language: "go",
      tier: "midrise",
    });
    store.disconnect();
  });

  it("sends diff.request for a building click", () => {
    const store = createWsStore({
      url: "ws://127.0.0.1:4747/ws",
      WebSocketImpl: FakeSocket as unknown as typeof WebSocket,
    });
    store.connect();
    latest().open();
    store.requestDiff("b_abc");
    expect(latest().sent).toHaveLength(1);
    expect(JSON.parse(latest().sent[0] ?? "")).toEqual({
      type: "diff.request",
      payload: { buildingId: "b_abc" },
    });
    store.disconnect();
  });

  it("records building.test and diff.response payloads", () => {
    const store = createWsStore({
      url: "ws://127.0.0.1:4747/ws",
      WebSocketImpl: FakeSocket as unknown as typeof WebSocket,
    });
    store.connect();
    latest().open();
    latest().emit({
      type: "city.snapshot",
      seq: 1,
      snapshotSeq: 1,
      payload: { name: "demo", buildings: [{ id: "b_abc", language: "go", tier: "house" }] },
    });
    latest().emit({
      type: "building.test",
      seq: 2,
      payload: { buildingId: "b_abc", status: "fail", previous: "pass" },
    });
    latest().emit({
      type: "diff.response",
      seq: 3,
      payload: { buildingId: "b_abc", path: "main.go", preview: "package main" },
    });
    const state = store.getState();
    expect(state.tests.b_abc?.status).toBe("fail");
    expect(state.diff?.path).toBe("main.go");
    store.clearDiff();
    expect(store.getState().diff).toBeNull();
    store.disconnect();
  });
});
