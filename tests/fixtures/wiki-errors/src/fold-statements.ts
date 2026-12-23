import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function lowest(prices: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  return prices.reduceRight((low: number, price: PositiveOrZeroNumber): number => {
    const lower = price < low ? price : low;
    return lower;
  }, 5);
}
