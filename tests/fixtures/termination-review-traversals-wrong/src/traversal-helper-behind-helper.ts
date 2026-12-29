const shared = new Set<number>([1]);
function add(list: Set<number>, value: number): void {
  list.add(value);
}
function through(list: Set<number>, value: number): void {
  add(list, value);
}
export function run(): void {
  const other = new Set<number>();
  for (const value of shared) {
    through(other, value + 1);
    through(shared, value + 1);
  }
}
