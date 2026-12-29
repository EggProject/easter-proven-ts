function put(this: void, list: number[], other: number[]): void {
  other.push(list.length);
}
export function run(): number {
  const values = [1];
  const fresh: number[] = [];
  for (const value of values) {
    put(values, fresh);
  }
  return fresh.length;
}
