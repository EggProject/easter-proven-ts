import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Box { price: number }
const { max } = Math;
const write = console.log;
function run(price: number): number {
  write("price");
  return max(price, 1);
}
export function use(product: Box): PositiveOrZeroNumber {
  if (product.price !== 5) { return 0; }
  run(1);
  return product.price - 5;
}
