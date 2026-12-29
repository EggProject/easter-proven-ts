function append(list: number[]): void {
  list.push(1);
}
const lists: number[][] = [[1]];
export function run(): void {
  const other: number[] = [];
  for (const value of lists[0] ?? []) {
    append(other);
    append(lists[0] ?? other);
  }
}
