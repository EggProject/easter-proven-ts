export function setAsAny(items: Set<number>, adder: any): number {
  let n = 0;
  for (const item of items) {
    adder.add(item + 1);
  }
  return n;
}
export const probe = (): number => {
  const items = new Set<number>([1]);
  return setAsAny(items, items);
};
