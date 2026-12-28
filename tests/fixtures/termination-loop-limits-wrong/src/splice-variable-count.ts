export function spliceVariableCount(from: readonly string[], count: number): number {
  const rest = [...from];
  while (rest.length > 0) {
    rest.splice(0, count);
  }
  return 1;
}
export const probe = (): unknown => spliceVariableCount(["a"], 0);
