const shared = new Set<number>([1]);
function append(list: Set<number>, value: number): void {
  list.add(value);
}
export function run(): void {
  const other = new Set<number>();
  for (const value of shared) {
    append.call(undefined, shared, value + 1 + other.size);
  }
}
