import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Offer {
  readonly price?: PositiveOrZeroNumber;
}
function need(price: PositiveOrZeroNumber): number {
  return price;
}
export function offered(offer: Offer): number {
  const { price = need(-1) } = offer;
  return price;
}

export function keyed(): object {
  return { [need(-1)]: 1 };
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
