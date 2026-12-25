import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
export interface Box { price: number }
const shared: Box = { price: 5 };
class Loud { toString(): string { void shared.price; return "a"; } }
function run(key: any): boolean { return key in { a: 1 }; }
export function wrong(product: Box, key: any): PositiveOrZeroNumber {
  if (product.price !== 5) { return 0; }
  run(key);
  return product.price - 5;
}
export function use(): PositiveOrZeroNumber { return wrong(shared, new Loud()); }
