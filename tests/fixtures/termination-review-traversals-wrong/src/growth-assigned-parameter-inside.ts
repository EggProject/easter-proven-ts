function append(list: number[], values: number[], value: number): void {
  list = values;
  list.push(value);
}
export function run(): void {
  const values: number[] = [1];
  const other: number[] = [];
  for (const value of values) {
    append(other, values, value);
  }
}
