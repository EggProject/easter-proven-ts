import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
export interface Box { price: number }
const shared: Box = { price: 5 };
function spoil(): number { void shared.price; return 1; }
class Loud { valueOf(): number { return spoil(); } }
export function use(): PositiveOrZeroNumber { return wrong(shared, new Loud()); }
function wrong(product: Box, loud: Loud): PositiveOrZeroNumber {
  if (product.price !== 5) { return 0; }
  Math.abs(loud as unknown as number);
  return product.price - 5;
}
