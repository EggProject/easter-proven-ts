function append(list: Set<number>): void {
  list.add(list.size + 1);
}
export function run(): void {
  const values = new Set<number>([1]);
  const lists = [values];
  const other = new Set<number>();
  for (const value of values) {
    append(other);
    append(lists[0] ?? other);
  }
}
