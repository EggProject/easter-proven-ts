export function unionAlias(
  rows: readonly (readonly number[] | ReadonlySet<number>)[],
  same: Set<number>,
): number {
  let count = 0;
  for (const row of rows) {
    for (const value of row) {
      same.add(value + 1);
      count = 1;
    }
  }
  return count;
}
export const probe = (): unknown =>
  (() => {
    const one = new Set([1]);
    return unionAlias([one], one);
  })();
