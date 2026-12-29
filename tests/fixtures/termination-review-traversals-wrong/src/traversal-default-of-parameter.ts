const shared = new Set<number>([1]);
function append(value: number, list: Set<number> = shared): void {
  list.add(value);
}
export function run(): void {
  for (const value of shared) {
    append(value + 1);
  }
}
