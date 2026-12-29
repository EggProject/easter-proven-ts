function add(list: Set<number>, value: number): void {
  list.add(value);
}
function through(list: Set<number>, value: number): void {
  add(list, value);
}
export function run(): number {
  const shared = new Set<number>([1]);
  const other = new Set<number>();
  const third = new Set<number>();
  for (const value of shared) {
    through(other, value + 1);
    through(third, value + 1);
  }
  return other.size + third.size;
}
