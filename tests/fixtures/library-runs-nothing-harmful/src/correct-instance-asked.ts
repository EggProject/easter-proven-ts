import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
export interface Box { price: number }
const shared: Box = { price: 5 };
function spoil(): number { void shared.price; return 1; }
class Tester { static [Symbol.hasInstance](value: unknown): boolean { spoil(); return true; } }
export function use(): PositiveOrZeroNumber { return wrong(shared); }
function wrong(product: Box): PositiveOrZeroNumber {
  if (product.price !== 5) { return 0; }
  const is = product instanceof Tester;
  return product.price - 5;
}
