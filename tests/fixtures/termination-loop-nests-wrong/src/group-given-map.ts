export function groupGivenMap(from: readonly string[], result: Map<string, string[]>): number {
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
export const probe = (): unknown =>
  (() => {
    const all = ["a"];
    return groupGivenMap(all, new Map([["a", all]]));
  })();
