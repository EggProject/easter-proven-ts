export function runMapGrowsWrong(groups: Map<string, number[]>, key: string): number {
  const lines: readonly number[] = groups.get(key) ?? [];
  let last: number = 0;
  for (let index: number = 0; index < lines.length; index += 1) { last = index; groups.get("a")?.push(1); }
  return last;
}
