import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function spoil(prices: Map<string, PositiveOrZeroNumber>): void {
  prices.set("tea", -1);
}
export function counterpart(prices: Map<string, PositiveOrZeroNumber>): void {
  prices.set("tea", 1);
}
