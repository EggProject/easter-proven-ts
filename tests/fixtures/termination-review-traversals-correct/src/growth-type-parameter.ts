function fill<M extends Map<number, number>>(source: Map<number, number>, target: M): void {
  for (const [key] of source) {
    target.set(key + 1, 1);
  }
}
export function run(): number {
  const all = new Map<number, number>([[1, 1]]);
  const other = new Map<number, number>();
  fill(all, other);
  return other.size;
}
