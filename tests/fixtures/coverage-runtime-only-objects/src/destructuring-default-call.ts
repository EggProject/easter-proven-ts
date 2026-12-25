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
export function deleted(record: Record<string, number>): void {
  delete record[need(-1)];
}

export function offeredToCallback(prices: readonly (number | undefined)[]): void {
  prices.forEach((_price: number | undefined = need(-1)): void => {});
}
