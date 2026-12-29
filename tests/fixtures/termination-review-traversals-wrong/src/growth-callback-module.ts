function append(list: number[], value: number): void {
  list.push(value);
}
const lists: number[][] = [[1]];
export function run(): void {
  const other: number[] = [];
  for (const value of lists[0] ?? []) {
    append(other, value);
    lists.forEach(append);
  }
}
