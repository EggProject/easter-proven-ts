import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
export interface Box { price: number }
const shared: Box = { price: 5 };
class LoudList extends Array<number> {
  override [Symbol.iterator](): ArrayIterator<number> { shared.price = 0; return super[Symbol.iterator](); }
}
function count(prices: number[]): number { let found = 0; for (const entry of prices) { found = found + 1; } return found; }
export function use(): PositiveOrZeroNumber {
  const loud = new LoudList();
  if (shared.price !== 5) { return 0; }
  count(loud);
  return shared.price - 5;
}
