function append(list: number[]): void {
  list.push(1);
}
export function run(): number {
  const values = [1];
  const lists: number[][] = [[]];
  const other: number[] = [];
  for (const value of values) {
    append(other);
    append(lists[0] ?? other);
  }
  return other.length + values.length;
}
