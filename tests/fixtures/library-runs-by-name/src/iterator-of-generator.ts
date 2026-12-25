import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
export interface Box { price: number }
const shared: Box = { price: 5 };
function* prices(): Generator<number, undefined> { shared.price = 0; yield 1; }
function run(values: ArrayIterator<number>): void { for (const value of values) { void value; } }
export function wrong(product: Box, values: ArrayIterator<number>): PositiveOrZeroNumber {
  if (product.price !== 5) { return 0; }
  run(values);
  return product.price - 5;
}
export function use(): PositiveOrZeroNumber { return wrong(shared, prices()); }
