class Adder {
  add(value: number): this {
    return this;
  }
}
export function setAsClass(items: Set<number>, adder: Adder): number {
  let n = 0;
  for (const item of items) {
    adder.add(item + 1);
  }
  return n;
}
export const probe = (): number => {
  const items = new Set<number>([1]);
  return setAsClass(items, items as unknown as Adder);
};
