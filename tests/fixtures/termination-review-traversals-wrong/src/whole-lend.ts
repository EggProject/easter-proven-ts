function put(this: void, list: Set<number>, other: Set<number>, value: number): void {
  list.add(value + other.size);
}
export function f(values: Set<number>): void {
  const other = new Set<number>();
  for (const value of values) {
    put(values, other, value + 1);
  }
}
