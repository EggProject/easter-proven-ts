export function groupSameList(from: string[]): number {
  const result = new Map<string, string[]>();
  result.set("a", from);
  let count = 0;
  for (const value of from) {
    const names = result.get(value);
    if (names === undefined) {
      result.set(value, [value]);
    } else {
      names.push(value);
    }
    count = 1;
  }
  return count;
}
export const probe = (): unknown => groupSameList(["a"]);
