import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Box { price: number }
function run(price: number, items: readonly Box[]): void {
  console.log("price", price);
  console.log(`price ${price}`, items.length);
  console.log({ price });
  console.table([{ price }]);
  console.error("%d", price);
}
export function use(product: Box): PositiveOrZeroNumber {
  if (product.price !== 5) { return 0; }
  run(1, [{ price: 1 }]);
  return product.price - 5;
}
