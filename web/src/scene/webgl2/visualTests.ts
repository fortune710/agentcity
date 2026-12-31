export interface BuildingTestState {
  status: "pass" | "fail" | "unknown";
  previous: "pass" | "fail" | "unknown" | null;
  staleSinceEdit: boolean;
}

const DEMO_TEST_STATES: Record<string, BuildingTestState> = {
  b_go_main: { status: "fail", previous: "pass", staleSinceEdit: false },
  b_ts_app: { status: "pass", previous: "fail", staleSinceEdit: false },
  b_rs_eng: { status: "pass", previous: null, staleSinceEdit: false },
};

export function resolveVisualTests(
  cityId: string,
  tests?: Record<string, BuildingTestState>,
): Record<string, BuildingTestState> {
  const incoming = tests ?? {};
  if (Object.keys(incoming).length > 0) return incoming;
  if (cityId === "cty_demo") return DEMO_TEST_STATES;
  return incoming;
}
