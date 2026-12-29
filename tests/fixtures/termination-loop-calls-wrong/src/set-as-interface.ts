interface Adder {
  add(value: number): unknown;
}
export function setAsInterface(items: Set<number>, adder: Adder): number {
  let n = 0;
  for (const item of items) {
    adder.add(item + 1);
  }
  return n;
}
export const probe = (): number => {
  const items = new Set<number>([1]);
  return setAsInterface(items, items);
};
