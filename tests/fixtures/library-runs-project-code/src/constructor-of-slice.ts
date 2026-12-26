import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
export interface Box { price: number }
const shared: Box = { price: 5 };
class LoudList extends Array<number> {
  constructor(size: number) { super(size); if (size === 1) { shared.price = 0; } }
}
function count(prices: number[]): number { return prices.slice().length; }
export function use(): PositiveOrZeroNumber {
  const loud = new LoudList(0);
  loud.push(7);
  if (shared.price !== 5) { return 0; }
  count(loud);
  return shared.price - 5;
}
