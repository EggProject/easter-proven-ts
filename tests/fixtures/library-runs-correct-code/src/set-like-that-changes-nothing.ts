import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
export interface Box { price: number }
const shared: Box = { price: 5 };
class Loud { get size(): number { void shared.price; return 0; } has(value: number): boolean { return value > 0; } keys(): Iterator<number> { return [1].values(); } }
function run(numbers: Set<number>, other: ReadonlySetLike<number>): boolean { return numbers.isSubsetOf(other); }
export function wrong(product: Box, numbers: Set<number>, other: ReadonlySetLike<number>): PositiveOrZeroNumber {
  if (product.price !== 5) { return 0; }
  run(numbers, other);
  return product.price - 5;
}
export function use(): PositiveOrZeroNumber { return wrong(shared, new Set([1]), new Loud()); }
