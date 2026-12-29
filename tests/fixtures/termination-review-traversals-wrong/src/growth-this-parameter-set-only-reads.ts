const values = new Set<number>([1]);
function grow(this: void, list: Set<number>): void {
  list.add(list.size + 1);
}
export function run(): void {
  for (const value of values) {
    grow(values);
  }
}
