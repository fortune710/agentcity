import { logger } from "../lib/logger";

/** Who else is looking at a city, as the server tells it. */

export interface GroundPoint {
  x: number;
  z: number;
}

export interface Teammate {
  sessionId: string;
  userId: string;
  username: string;
  avatarUrl: string;
  pos: GroundPoint | null;
  focusedBuildingId: string | null;
}

export interface Move {
  pos?: GroundPoint;
  focusedBuildingId?: string | null;
}

export interface PresenceStore {
  connect: () => void;
  close: () => void;
  subscribe: (listener: () => void) => () => void;
  getSnapshot: () => readonly Teammate[];
  /** Where this user is now. It is sent at most ten times a second. */
  move: (move: Move) => void;
}

const SEND_EVERY_MS = 100;
/** The server repeats each teammate every 10 s, so this is two missed. */
const STALE_MS = 25_000;
const SWEEP_MS = 5_000;
const RETRY_MS = [1_000, 2_000, 5_000, 10_000, 30_000];
/** A connection that holds this long was a good one. */
const STEADY_MS = 5_000;
/** What the server closes with when the city may no longer be seen. */
const ACCESS_ENDED = 1008;

type Fields = Record<string, unknown>;

const isFields = (value: unknown): value is Fields => typeof value === "object" && value !== null;
const text = (value: unknown): string => (typeof value === "string" ? value : "");

function point(value: unknown): GroundPoint | null {
  if (!isFields(value) || typeof value.x !== "number" || typeof value.z !== "number") return null;
  return { x: value.x, z: value.z };
}

function parse(data: unknown): Fields | null {
  try {
    const message: unknown = JSON.parse(text(data));
    return isFields(message) && typeof message.sessionId === "string" ? message : null;
  } catch {
    return null;
  }
}

function teammateFrom(message: Fields): Teammate {
  return {
    sessionId: text(message.sessionId),
    userId: text(message.userId),
    username: text(message.username),
    avatarUrl: text(message.avatarUrl),
    pos: point(message.pos),
    focusedBuildingId: text(message.focusedBuildingId) || null,
  };
}

/** The teammates heard from lately, and who wants to know when that changes. */
function createRoster() {
  const seen = new Map<string, { teammate: Teammate; at: number }>();
  const listeners = new Set<() => void>();
  let snapshot: readonly Teammate[] = [];
  const publish = () => {
    snapshot = [...seen.values()].map((entry) => entry.teammate);
    for (const listener of listeners) listener();
  };
  return {
    subscribe: (listener: () => void) => {
      listeners.add(listener);
      return () => {
        listeners.delete(listener);
      };
    },
    getSnapshot: () => snapshot,
    put: (teammate: Teammate) => {
      const before = seen.get(teammate.sessionId)?.teammate;
      const same = before !== undefined && JSON.stringify(before) === JSON.stringify(teammate);
      seen.set(teammate.sessionId, { teammate: same ? before : teammate, at: Date.now() });
      if (!same) publish();
    },
    remove: (sessionId: string) => {
      if (seen.delete(sessionId)) publish();
    },
    sweep: () => {
      const dead = [...seen].filter(([, entry]) => Date.now() - entry.at > STALE_MS);
      for (const [sessionId] of dead) seen.delete(sessionId);
      if (dead.length > 0) publish();
    },
    clear: () => {
      if (seen.size === 0) return;
      seen.clear();
      publish();
    },
  };
}

/** Says where the user is, no more often than the server wants to hear it. */
function createSender(socket: () => WebSocket | null) {
  let mine: { pos?: GroundPoint; focusedBuildingId?: string } = {};
  let sent = "";
  let sentAt = -Infinity;
  let timer: ReturnType<typeof setTimeout> | undefined;
  const send = () => {
    timer = undefined;
    const open = socket();
    const message = JSON.stringify({ type: "presence.update", ...mine });
    if (open?.readyState !== 1 || message === sent || Object.keys(mine).length === 0) return;
    open.send(message);
    sent = message;
    sentAt = Date.now();
  };
  const schedule = () => {
    if (timer !== undefined) return;
    const wait = sentAt + SEND_EVERY_MS - Date.now();
    if (wait <= 0) send();
    else timer = setTimeout(send, wait);
  };
  return {
    move: ({ pos, focusedBuildingId }: Move) => {
      if (pos) mine = { ...mine, pos };
      if (focusedBuildingId !== undefined) {
        const { focusedBuildingId: _before, ...rest } = mine;
        mine = focusedBuildingId ? { ...rest, focusedBuildingId } : rest;
      }
      schedule();
    },
    /** A new connection has heard nothing yet. */
    again: () => {
      sent = "";
      send();
    },
    stop: () => {
      clearTimeout(timer);
      timer = undefined;
    },
  };
}

/**
 * self is the signed-in user, who is not shown to themselves. onAccessEnded is
 * called when the server says this user may no longer see the city.
 */
export function createPresenceStore(
  url: string,
  self: string,
  Socket: typeof WebSocket = WebSocket,
  onAccessEnded: () => void = () => undefined,
): PresenceStore {
  const roster = createRoster();
  let socket: WebSocket | null = null;
  const sender = createSender(() => socket);
  let retry: ReturnType<typeof setTimeout> | undefined;
  let sweep: ReturnType<typeof setInterval> | undefined;
  let steady: ReturnType<typeof setTimeout> | undefined;
  let failures = 0;

  const hear = (data: unknown) => {
    const message = parse(data);
    if (message?.type === "presence.leave") roster.remove(text(message.sessionId));
    else if (message?.type === "presence.state" && message.username !== self) {
      roster.put(teammateFrom(message));
    }
  };

  const open = () => {
    const next = new Socket(url);
    socket = next;
    next.onopen = () => {
      // Not at once: a server too busy to keep us accepts and then closes.
      steady = setTimeout(() => {
        failures = 0;
      }, STEADY_MS);
      logger.info("presence.ws_connected");
      sender.again();
    };
    next.onmessage = (event) => {
      hear(event.data);
    };
    next.onclose = (event) => {
      socket = null;
      clearTimeout(steady);
      roster.clear();
      logger.info("presence.ws_disconnected", { code: event.code });
      if (event.code === ACCESS_ENDED) {
        onAccessEnded();
        return;
      }
      retry = setTimeout(open, RETRY_MS[Math.min(failures, RETRY_MS.length - 1)]);
      failures += 1;
    };
  };

  return {
    connect: () => {
      failures = 0;
      clearInterval(sweep); // after access ended, one is still running
      sweep = setInterval(roster.sweep, SWEEP_MS);
      open();
    },
    close: () => {
      clearTimeout(retry);
      clearTimeout(steady);
      clearInterval(sweep);
      sender.stop();
      const last = socket;
      socket = null;
      if (last) {
        last.onclose = null;
        last.onmessage = null;
        last.onopen = null;
        last.close();
      }
      roster.clear();
    },
    subscribe: roster.subscribe,
    getSnapshot: roster.getSnapshot,
    move: sender.move,
  };
}
