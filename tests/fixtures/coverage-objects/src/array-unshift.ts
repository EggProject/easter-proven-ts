import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function added(prices: PositiveOrZeroNumber[]): void {
  prices.unshift(1);
}
export function addedWrong(prices: PositiveOrZeroNumber[]): void {
  prices.unshift(-1);
}
