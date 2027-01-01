export function spliceInserts(from: readonly string[]): number {
  const rest = [...from];
  while (rest.length > 0) {
    rest.splice(0, 1, "b");
  }
  return 1;
}
export const probe = (): unknown => spliceInserts(["a"]);
