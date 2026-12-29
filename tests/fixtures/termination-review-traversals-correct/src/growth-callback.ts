function append(list: number[], value: number): void {
  list.push(value);
}
export function run(): number {
  const values = [1];
  const lists: number[][] = [[]];
  const other: number[] = [];
  for (const value of values) {
    append(other, value);
    lists.forEach(append);
  }
  return other.length;
}
