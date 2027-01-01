function append(list: number[], value: number): void {
  list.push(value);
}
export function run(): void {
  const values = [1];
  const lists = [values];
  const other: number[] = [];
  for (const value of values) {
    append(other, value);
    lists.forEach(append);
  }
}
