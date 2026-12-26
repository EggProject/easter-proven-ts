import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
export interface Box { price: number }
const shared: Box = { price: 5 };
function spoil(): number { void shared.price; return 1; }
class Loud { toString(): string { spoil(); return 'a'; } }
export function use(): PositiveOrZeroNumber { return wrong(shared, new Loud()); }
function wrong(product: Box, loud: any): PositiveOrZeroNumber {
  if (product.price !== 5) { return 0; }
  const one = ({ a: 1 } as any)[loud];
  return product.price - 5;
}
