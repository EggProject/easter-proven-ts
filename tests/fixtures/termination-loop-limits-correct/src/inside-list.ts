export function insideList(
  names: readonly string[],
  from: ReadonlyMap<string, readonly string[]>,
): string[] {
  const count: string[] = [];
  for (const name of names) {
    for (const value of from.get(name) ?? []) {
      count.push(value);
    }
  }
  return count;
}
export const probe = (): unknown => insideList(["a"], new Map([["a", ["x"]]]));
