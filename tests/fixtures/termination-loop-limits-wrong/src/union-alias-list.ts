export function unionAliasList(
  rows: readonly (readonly number[] | ReadonlySet<number>)[],
  same: number[],
): number {
  let count = 0;
  for (const row of rows) {
    for (const value of row) {
      same.push(value);
      count = 1;
    }
  }
  return count;
}
export const probe = (): unknown =>
  (() => {
    const one = [1];
    return unionAliasList([one], one);
  })();
