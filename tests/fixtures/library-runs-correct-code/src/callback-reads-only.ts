import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
export interface Box { price: number }
const shared: Box = { price: 5 };
export function use(prices: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  let count: number = 0;
  prices.forEach((price: PositiveOrZeroNumber): void => { count += 1; });
  const doubled: number[] = prices.map((price: PositiveOrZeroNumber): number => { count += 1; return price; });
  return shared.price === 5 ? shared.price - 5 : 0;
}
