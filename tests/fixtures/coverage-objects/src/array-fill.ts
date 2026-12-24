import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function filled(prices: PositiveOrZeroNumber[]): void {
  prices.fill(1);
}
export function filledWrong(prices: PositiveOrZeroNumber[]): void {
  prices.fill(-1);
}
