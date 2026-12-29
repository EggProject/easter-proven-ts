export function spliceUndefined(from: readonly string[]): number {
  const rest = [...from];
  const count = undefined as unknown as number;
  while (rest.length > 0) {
    rest.splice(0, count);
  }
  return 1;
}
export const probe = (): unknown => spliceUndefined(["a"]);
