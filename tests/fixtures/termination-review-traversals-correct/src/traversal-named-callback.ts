let sum = 0;
function count(value: number): void {
  sum += value;
}
export function run(): number {
  new Set<number>([1, 2]).forEach(count);
  return sum;
}
