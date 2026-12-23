import type { NonNegative } from "@easter-proven-ts/types";

export function lowest(prices: readonly NonNegative[]): NonNegative {
  return prices.reduceRight((low: number, price: NonNegative): number => {
    const lower = price < low ? price : low;
    return lower;
  }, 5);
}
