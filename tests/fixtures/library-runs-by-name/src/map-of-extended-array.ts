import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
export interface Box { price: number }
const shared: Box = { price: 5 };
function spoil(): number { shared.price = 0; return 1; }
class Loud extends Array<number> { override map(): any[] { spoil(); return []; } }
export function use(): PositiveOrZeroNumber { return wrong(shared, new Loud()); }
function wrong(product: Box, loud: number[]): PositiveOrZeroNumber {
  if (product.price !== 5) { return 0; }
  loud.map((one: number): number => one);
  return product.price - 5;
}
