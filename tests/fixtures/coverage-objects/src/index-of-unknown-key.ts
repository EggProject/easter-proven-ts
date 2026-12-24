import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function priceOf(prices: { readonly tea: PositiveOrZeroNumber; readonly milk: PositiveOrZeroNumber }, name: "tea" | "milk"): PositiveOrZeroNumber {
  return prices[name];
}
