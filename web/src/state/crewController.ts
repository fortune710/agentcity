export const DRIVE_MS = 2400;
/** Agents that crash or lose the server never send a stop hook. */
export const STALE_MS = 10 * 60 * 1000;
export const CURB_SLOTS = 3;

export interface Truck {
  session: string;
  /** Building id the current leg starts at; null is the depot. */
  from: string | null;
  fromSlot: number;
  /** Building id the current leg ends at; null is the depot. */
  to: string | null;
  slot: number;
  progress: number;
}

export type CrewEvent =
  "work_truck.dispatched" | "work_truck.departed" | "crew.deployed" | "test_lamp.lit";

export type CrewLog = (
  event: CrewEvent,
  fields: { building_id: string; agent_session_id: string; truck_count: number },
) => void;

interface Job extends Truck {
  /** Where to head once this leg ends; undefined stays put. */
  next?: string | null;
  quietMs: number;
}

/** Tracks one work truck per agent session, independent of how it is drawn. */
export function createCrewController(onLog: CrewLog = () => undefined) {
  const jobs = new Map<string, Job>();

  function freeSlot(building: string, session: string): number {
    const taken = new Set<number>();
    for (const job of jobs.values()) {
      if (job.session !== session && job.to === building) taken.add(job.slot);
    }
    let slot = 0;
    while (taken.has(slot)) slot += 1;
    return slot;
  }

  /** Moves a truck waiting behind the "+N" badge into a curb slot that opened. */
  function promote(building: string | null, slot: number): void {
    if (building === null || slot >= CURB_SLOTS) return;
    const waiting = [...jobs.values()].find((job) => job.to === building && job.slot >= CURB_SLOTS);
    if (waiting) waiting.slot = slot;
  }

  function log(event: Parameters<CrewLog>[0], building: string, session: string): void {
    onLog(event, { building_id: building, agent_session_id: session, truck_count: jobs.size });
  }

  function startLeg(job: Job, to: string | null): void {
    const left = job.to;
    const leftSlot = job.slot;
    job.from = left;
    job.fromSlot = leftSlot;
    job.to = to;
    job.slot = to === null ? 0 : freeSlot(to, job.session);
    job.progress = 0;
    job.next = undefined;
    promote(left, leftSlot);
    if (to !== null) log("work_truck.dispatched", to, job.session);
    else if (left !== null) log("work_truck.departed", left, job.session);
  }

  function head(job: Job, to: string | null): void {
    if (job.progress < 1) job.next = to === job.to ? undefined : to;
    else if (to !== job.to) startLeg(job, to);
  }

  function arrive(job: Job): void {
    if (job.next !== undefined) startLeg(job, job.next);
    else if (job.to === null) jobs.delete(job.session);
  }

  return {
    dispatch(building: string, session: string): void {
      const job = jobs.get(session);
      if (job) {
        job.quietMs = 0;
        head(job, building);
        return;
      }
      const slot = freeSlot(building, session);
      const leg = { from: null, fromSlot: 0, to: building, slot, progress: 0, quietMs: 0 };
      jobs.set(session, { session, ...leg });
      log("work_truck.dispatched", building, session);
    },
    touch(session: string): void {
      const job = jobs.get(session);
      if (job) job.quietMs = 0;
    },
    leave(session: string): void {
      const job = jobs.get(session);
      if (job) head(job, null);
    },
    advance(elapsedMs: number): boolean {
      let moved = false;
      for (const job of jobs.values()) {
        if (job.progress < 1) {
          moved = true;
          job.progress = Math.min(1, job.progress + elapsedMs / DRIVE_MS);
          if (job.progress === 1) arrive(job);
        }
        job.quietMs += elapsedMs;
        if (job.quietMs >= STALE_MS && job.to !== null && job.next !== null) {
          moved = true;
          head(job, null);
        }
      }
      return moved;
    },
    /** The building a session is heading to or parked at. */
    destination(session: string): string | null {
      const job = jobs.get(session);
      if (!job) return null;
      return job.next === undefined ? job.to : job.next;
    },
    count(): number {
      return jobs.size;
    },
    trucks(): Truck[] {
      return [...jobs.values()].map(({ session, from, fromSlot, to, slot, progress }) => ({
        session,
        from,
        fromSlot,
        to,
        slot,
        progress,
      }));
    },
    /** Drops trucks whose destination no longer exists. */
    retain(buildingIds: ReadonlySet<string>): void {
      for (const job of jobs.values()) {
        if (job.from !== null && !buildingIds.has(job.from)) job.from = null;
        if (typeof job.next === "string" && !buildingIds.has(job.next)) job.next = undefined;
        if (job.to !== null && !buildingIds.has(job.to)) jobs.delete(job.session);
      }
    },
    hasWork(): boolean {
      return jobs.size > 0;
    },
    reset(): void {
      jobs.clear();
    },
  };
}
