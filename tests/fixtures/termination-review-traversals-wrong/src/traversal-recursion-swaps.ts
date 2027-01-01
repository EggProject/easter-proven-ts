const shared = new Set<number>([1]);
function fill(first: Set<number>, second: Set<number>, value: number, depth: 0 | 1): void {
  first.add(value);
  if (depth === 0) {
    fill(second, first, value, 1);
  }
}
export function run(): void {
  const other = new Set<number>();
  for (const value of shared) {
    fill(other, shared, value + 1, 0);
  }
}
