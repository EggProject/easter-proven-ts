import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function counted(prices: ReadonlySet<number>): PositiveOrZeroNumber {
  return prices.has(1) ? prices.size - 1 : prices.size;
}
export function kept(): PositiveOrZeroNumber {
  const prices = new Set<PositiveOrZeroNumber>([1]);
  prices.delete(1);
  prices.clear();
  return prices.size;
}
