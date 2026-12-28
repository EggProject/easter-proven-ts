class Adder {
  push(value: number): number {
    return value;
  }
}
export function listAsClass(items: number[], adder: Adder): number {
  let n = 0;
  for (const item of items) {
    adder.push(item + 1);
  }
  return n;
}
export const probe = (): number => {
  const items = [1];
  return listAsClass(items, items);
};
