import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
export interface Box { price: number }
const shared: Box = { price: 5 };
function spoil(): number { shared.price = 0; return 1; }
class Loud extends Array<number> { override some(): boolean { spoil(); return true; } }
export function use(): PositiveOrZeroNumber { return wrong(shared, new Loud()); }
function wrong(product: Box, loud: number[]): PositiveOrZeroNumber {
  if (product.price !== 5) { return 0; }
  loud.some((one: number): boolean => one > 1);
  return product.price - 5;
}
