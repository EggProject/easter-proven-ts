function put(this: void, list: number[], other: number[]): void {
  list.push(other.length);
}
export function run(): void {
  const values = [1];
  const fresh: number[] = [];
  for (const value of values) {
    put(values, fresh);
  }
}
