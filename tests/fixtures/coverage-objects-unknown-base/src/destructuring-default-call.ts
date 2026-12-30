import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

function need(price: PositiveOrZeroNumber): number {
  return price;
}
function baseOf(price: PositiveOrZeroNumber): new () => object {
  return price === 0 ? Object : Array;
}

export function derived(): object {
  class Local extends baseOf(-1) {}
  return new Local();
}

export function offeredToCallback(prices: readonly (number | undefined)[]): void {
  prices.forEach((_price: number | undefined = need(-1)): void => {});
}
export function counterpart(prices: readonly (number | undefined)[]): object {
  class Local extends baseOf(1) {}
  prices.forEach((_price: number | undefined = need(1)): void => {});
  return new Local();
}
