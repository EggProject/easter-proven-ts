import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Offer {
  readonly price?: PositiveOrZeroNumber;
}
function need(price: PositiveOrZeroNumber): number {
  return price;
}
export function offered(offer: Offer): number {
  const { price = need(1) } = offer;
  return price;
}
export function offeredWrong(offer: Offer): number {
  const { price = need(-1) } = offer;
  return price;
}
export function offeredInAnArrayWrong(prices: readonly number[]): number {
  const [price = need(-1)] = prices;
  return price;
}
