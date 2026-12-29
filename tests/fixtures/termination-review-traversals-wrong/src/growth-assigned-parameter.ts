const shared: number[] = [1];
function append(list: number[], value: number): void {
  list = shared;
  list.push(value);
}
export function run(): void {
  const other: number[] = [];
  for (const value of shared) {
    append(other, value);
  }
}
