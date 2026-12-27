import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
export interface Box { price: number }
const shared: Box = { price: 5 };
const loud: Box = Object.create({}, { price: { get(): number { void shared.price; return 1; } } });
function run(box: Box): number { return box.price; }
export function wrong(product: Box, other: Box): PositiveOrZeroNumber {
  if (product.price !== 5) { return 0; }
  run(other);
  return product.price - 5;
}
export function use(): PositiveOrZeroNumber { return wrong(shared, loud); }
