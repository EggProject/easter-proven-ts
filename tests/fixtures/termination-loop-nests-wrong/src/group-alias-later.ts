export function groupAliasLater(from: string[]): number {
  const result = new Map<string, string[]>();
  const put = (map: Map<string, string[]>): void => {
    map.set("a", from);
  };
  put(result);
  let count = 0;
  for (const value of from) {
    const names = result.get(value) ?? [];
    names.push(value);
    result.set(value, names);
    count = 1;
  }
  return count;
}
export const probe = (): unknown => groupAliasLater(["a"]);
