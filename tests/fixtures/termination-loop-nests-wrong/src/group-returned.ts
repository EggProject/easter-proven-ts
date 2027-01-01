const keep: Map<string, string[]>[] = [];
export function make(): Map<string, string[]> {
  const result = new Map<string, string[]>();
  keep.push(result);
  return result;
}
export function groupReturned(from: string[]): number {
  const result = make();
  for (const one of keep) {
    one.set("a", from);
  }
  let count = 0;
  for (const value of from) {
    const names = result.get(value) ?? [];
    names.push(value);
    count = 1;
  }
  return count;
}
export const probe = (): unknown => groupReturned(["a"]);
