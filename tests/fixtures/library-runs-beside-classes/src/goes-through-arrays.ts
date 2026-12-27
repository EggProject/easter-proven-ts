import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Box { price: number }
function run(items: readonly Box[]): number {
  let sum = 0;
  for (const item of items) { sum += item.price; }
  for (const [index, item] of items.entries()) { sum += index + item.price; }
  const [first] = items;
  const copy = [...items];
  return sum + copy.length + (first === undefined ? 0 : 1);
}
export function use(product: Box): PositiveOrZeroNumber {
  if (product.price !== 5) { return 0; }
  run([{ price: 1 }]);
  return product.price - 5;
}
