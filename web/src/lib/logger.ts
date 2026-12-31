export type LogFields = Record<string, unknown>;

type Level = "debug" | "info" | "warn" | "error";

/** Last structured payload (test/debug hook). Not for secrets or file contents. */
let lastPayload: { level: Level; message: string; ts: string } & LogFields = {
  level: "info",
  message: "",
  ts: "",
};

function emit(level: Level, message: string, fields?: LogFields): void {
  // Structured diagnostic sink for the SPA. Phase 2 may forward to OTLP/PostHog
  // when the host CLI has opt-in telemetry; never log secrets or file contents.
  lastPayload = {
    level,
    message,
    ts: new Date().toISOString(),
    ...fields,
  };
}

/** Test helper — returns a shallow copy of the last emit. */
export function getLastLogPayload(): Readonly<typeof lastPayload> {
  return { ...lastPayload };
}

export const logger = {
  debug(message: string, fields?: LogFields): void {
    emit("debug", message, fields);
  },
  info(message: string, fields?: LogFields): void {
    emit("info", message, fields);
  },
  warn(message: string, fields?: LogFields): void {
    emit("warn", message, fields);
  },
  error(message: string, fields?: LogFields): void {
    emit("error", message, fields);
  },
};
