function count<T extends readonly number[] | undefined>(list: T): number {
  let sum = 0;
  if (list !== undefined) {
    for (const value of list) {
      sum += value;
    }
  }
  return sum;
}
export function run(): number {
  return count([1, 2]);
}
