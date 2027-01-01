export function listOrSet(rows: readonly (readonly number[] | ReadonlySet<number>)[]): string[] {
  const count: string[] = [];
  for (const row of rows) {
    for (const value of row) {
      count.push(value > 1 ? "a" : "b");
    }
  }
  return count;
}
export const probe = (): unknown => listOrSet([[1], new Set([1])]);
