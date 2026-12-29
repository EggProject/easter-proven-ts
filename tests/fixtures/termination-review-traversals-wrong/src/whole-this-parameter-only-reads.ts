const all = new Set<number>([1]);
function add(this: void, list: Set<number>, value: number): void {
  list.add(value);
}
export function f(): void {
  let next = 1;
  for (const value of all) {
    next += value;
    add(all, next);
  }
}
