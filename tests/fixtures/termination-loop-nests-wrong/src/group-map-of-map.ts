export function groupMapOfMap(from: string[]): number {
  const lists: [string, string[]][] = [["a", from]];
  const result = new Map<string, string[]>(lists);
  let count = 0;
  for (const value of from) {
    const names = result.get(value) ?? [];
    names.push(value);
    result.set(value, names);
    count = 1;
  }
  return count;
}
export const probe = (): unknown => groupMapOfMap(["a"]);
