import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
export interface Box { price: number }
const shared: Box = { price: 5 };
function pick(prices: number[], index: number): number { return prices[index] ?? 0; }
export function use(index: number): PositiveOrZeroNumber {
  const prices: number[] = [1];
  Object.defineProperty(prices, 0, { get(): number { shared.price = 0; return 1; } });
  if (shared.price !== 5) { return 0; }
  pick(prices, 0);
  return shared.price - 5;
}
