export function setAsListUnion(
  row: readonly number[] | ReadonlySet<number>,
  same: Set<number>,
): number {
  let count = 0;
  for (const value of row) {
    same.add(value + 1);
    count = 1;
  }
  return count;
}
export const probe = (): unknown =>
  (() => {
    const one = new Set([1]);
    return setAsListUnion(one, one);
  })();
