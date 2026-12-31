/** Map InstancedMesh instanceId → buildingId for click-to-diff. */

export function buildingIdFromInstance(
  instanceId: number | undefined,
  index: string[],
): string | null {
  if (instanceId === undefined || instanceId < 0 || instanceId >= index.length) {
    return null;
  }
  return index[instanceId] ?? null;
}
