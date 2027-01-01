export function groupRecord(from: readonly string[]): number {
  const result: Record<string, string[]> = {};
  for (const value of from) {
    const names = result[value] ?? [];
    names.push(value);
    result[value] = names;
  }
  return Object.keys(result).length;
}
export const probe = (): unknown => groupRecord(["a", "a"]);
