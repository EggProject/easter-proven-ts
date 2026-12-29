export function run(): number {
  let sum = 0;
  new Set<number>([1, 2]).forEach((value: number, key: number, all: Set<number>): void => {
    sum += value + key + all.size;
  });
  return sum;
}
