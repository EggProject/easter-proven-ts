import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

function need(price: PositiveOrZeroNumber): number {
  return price;
}

export function offeredToCallback(prices: readonly (number | undefined)[]): void {
  prices.forEach((_price: number | undefined = need(-1)): void => {});
}
