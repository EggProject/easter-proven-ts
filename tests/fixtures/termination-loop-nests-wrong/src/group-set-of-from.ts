export function groupSetOfFrom(from: string[]): number {
  const result = new Map<string, string[]>();
  let count = 0;
  for (const value of from) {
    const names = result.get(value) ?? from;
    names.push(value);
    result.set(value, names);
    count = 1;
  }
  return count;
}
export const probe = (): unknown => groupSetOfFrom(["a"]);
