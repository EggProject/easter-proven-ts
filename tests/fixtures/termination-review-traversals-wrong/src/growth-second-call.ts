function append(list: number[]): void {
  list.push(1);
}
export function run(): void {
  const values = [1];
  const lists = [values];
  const other: number[] = [];
  for (const value of values) {
    append(other);
    append(lists[0] ?? other);
  }
}
