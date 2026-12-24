import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function changed(prices: PositiveOrZeroNumber[]): void {
  prices[0] = 1;
}
export function changedWrong(prices: PositiveOrZeroNumber[]): void {
  prices[0] = -1;
}
