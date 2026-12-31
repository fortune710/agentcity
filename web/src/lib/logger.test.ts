import { describe, expect, it } from "vitest";
import { getLastLogPayload, logger } from "./logger";

describe("logger", () => {
  it("records structured fields without throwing", () => {
    logger.info("test_event", { city_id: "c1", duration_ms: 12 });
    const last = getLastLogPayload();
    expect(last.level).toBe("info");
    expect(last.message).toBe("test_event");
    expect(last.city_id).toBe("c1");
    expect(last.duration_ms).toBe(12);
    expect(typeof last.ts).toBe("string");
  });

  it("supports warn and error levels", () => {
    logger.warn("w", { ok: true });
    expect(getLastLogPayload().level).toBe("warn");
    logger.error("e", { code: 1 });
    expect(getLastLogPayload().level).toBe("error");
    expect(getLastLogPayload().code).toBe(1);
  });
});
