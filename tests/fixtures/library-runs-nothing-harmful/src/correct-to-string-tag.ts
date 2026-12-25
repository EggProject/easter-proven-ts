import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
export interface Box { price: number }
const shared: Box = { price: 5 };
class Loud { get [Symbol.toStringTag](): string { void shared.price; return ""; } }
function run(loud: Loud): string { return loud.toString(); }
export function wrong(product: Box, loud: Loud): PositiveOrZeroNumber {
  if (product.price !== 5) { return 0; }
  run(loud);
  return product.price - 5;
}
export function use(): PositiveOrZeroNumber { return wrong(shared, new Loud()); }
