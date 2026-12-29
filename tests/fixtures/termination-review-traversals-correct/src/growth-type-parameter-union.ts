export function countOf<T extends ReadonlySet<number> | readonly number[]>(values: T): number {
  let count = 0;
  for (const value of values) {
    count += 1;
  }
  return count;
}
