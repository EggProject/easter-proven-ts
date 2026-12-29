const shared = new Set<number>([1]);
const other = new Set<number>();
function append(value: number, list: Set<number> = other): void {
  list.add(value);
}
export function run(): number {
  for (const value of shared) {
    append(value + 1);
  }
  return other.size;
}
