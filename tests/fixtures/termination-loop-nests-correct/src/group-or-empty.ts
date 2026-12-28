export function groupOrEmpty(from: readonly string[]): number {
  const result = new Map<string, string[]>();
  for (const value of from) {
    const names = result.get(value) ?? [];
    names.push(value);
    result.set(value, names);
  }
  return result.size;
}
export const probe = (): unknown => groupOrEmpty(["a", "a"]);
