function put(this: void, list: Set<number>, other: Set<number>): void {
  list.add(list.size + 1 + other.size);
}
export function run(): void {
  const values = new Set<number>([1]);
  const fresh = new Set<number>();
  for (const value of values) {
    put(values, fresh);
  }
}
