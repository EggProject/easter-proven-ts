const shared = new Set<number>([1]);
function append(list: Set<number>, value: number): void {
  ({ list } = { list: shared });
  list.add(value);
}
export function run(): void {
  const other = new Set<number>();
  for (const value of shared) {
    append(other, value + 1);
  }
}
