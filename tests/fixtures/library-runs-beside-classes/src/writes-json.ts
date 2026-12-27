import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Box { price: number }
function run(items: readonly Box[]): string {
  return JSON.stringify({ items, size: items.length }) + JSON.stringify(items);
}
export function use(product: Box): PositiveOrZeroNumber {
  if (product.price !== 5) { return 0; }
  run([{ price: 1 }]);
  return product.price - 5;
}
