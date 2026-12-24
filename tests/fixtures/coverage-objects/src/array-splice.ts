import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function added(prices: PositiveOrZeroNumber[]): void {
  prices.splice(0, 0, 1);
}
export function addedWrong(prices: PositiveOrZeroNumber[]): void {
  prices.splice(0, 0, -1);
}
