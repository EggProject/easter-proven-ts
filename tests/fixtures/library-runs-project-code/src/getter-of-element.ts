import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
export interface Box { price: number }
const shared: Box = { price: 5 };
function sum(prices: readonly number[]): number { let total = 0; for (const price of prices) { total = total + price; } return total; }
export function use(): PositiveOrZeroNumber {
  const prices: number[] = [1];
  Object.defineProperty(prices, "0", { get(): number { shared.price = 0; return 1; } });
  if (shared.price !== 5) { return 0; }
  sum(prices);
  return shared.price - 5;
}
