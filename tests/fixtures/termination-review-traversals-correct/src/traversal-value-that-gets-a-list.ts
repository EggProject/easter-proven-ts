const sum: (list: readonly number[]) => number = (list: readonly number[]): number => list.length;
export function run(): number {
  return sum([1, 2]);
}
