export function groupRecordAlias(from: string[]): number {
  const result: Record<string, string[]> = { a: from };
  let count = 0;
  for (const value of from) {
    const names = result[value] ?? [];
    names.push(value);
    result[value] = names;
    count = 1;
  }
  return count;
}
export const probe = (): unknown => groupRecordAlias(["a"]);
