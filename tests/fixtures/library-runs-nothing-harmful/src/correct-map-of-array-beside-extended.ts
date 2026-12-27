import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
export interface Box { price: number }
const shared: Box = { price: 5 };
function spoil(): number { void shared.price; return 1; }
class Loud extends Array<number> { override map(): any[] { spoil(); return []; } }
export function use(): PositiveOrZeroNumber { return wrong(shared, [1]); }
function run(loud: number[]): void { loud.map((one: number): number => one); }
function wrong(product: Box, loud: number[]): PositiveOrZeroNumber {
  if (product.price !== 5) { return 0; }
  run(loud);
  return product.price - 5;
}
