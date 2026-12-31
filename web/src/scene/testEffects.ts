export type TestVisual =
  | "none"
  | "fire"
  | "extinguish"
  | "craneFlag"
  | "smolder"
  | "fadedFlag";

export function resolveTestVisual(
  status: "pass" | "fail" | "unknown",
  previous: "pass" | "fail" | "unknown" | null,
  staleSinceEdit: boolean,
): TestVisual {
  if (staleSinceEdit) {
    if (status === "fail" || previous === "fail") return "smolder";
    if (status === "pass" || previous === "pass") return "fadedFlag";
    return "none";
  }
  if (status === "fail") return "fire";
  if (status === "pass" && previous === "fail") return "extinguish";
  if (status === "pass") return "craneFlag";
  return "none";
}
