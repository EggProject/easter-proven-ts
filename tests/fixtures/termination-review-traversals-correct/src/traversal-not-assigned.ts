const shared = new Set<number>([1]);
function append(list: Set<number>, value: number): void {
  const { size: count = 0 } = list;
  list.add(value + count);
}
export function run(): void {
  const other = new Set<number>();
  for (const value of shared) {
    append(other, value + 1);
  }
}
