import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
export interface Box { price: number }
const shared: Box = { price: 5 };
class LoudMap extends Map<string, number> {
  override [Symbol.iterator](): MapIterator<[string, number]> { shared.price = 0; return super[Symbol.iterator](); }
}
function count(prices: Map<string, number>): number { let found = 0; for (const entry of prices) { found = found + 1; } return found; }
export function use(): PositiveOrZeroNumber {
  const loud = new LoudMap();
  if (shared.price !== 5) { return 0; }
  count(loud);
  return shared.price - 5;
}
