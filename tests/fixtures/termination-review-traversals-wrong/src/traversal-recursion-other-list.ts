const shared = new Set<number>([1]);
const lists: Set<number>[] = [new Set<number>(), shared];
function fill(at: number, value: number): void {
  const list = lists[at];
  if (list !== undefined) {
    list.add(value);
    fill(at + 1, value);
  }
}
export function run(): void {
  for (const value of shared) {
    fill(0, value + 1);
  }
}
