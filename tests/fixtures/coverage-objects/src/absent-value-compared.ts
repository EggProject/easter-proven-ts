import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Offer {
  readonly discount?: PositiveOrZeroNumber;
}
export function elementWithItself(prices: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  const price = prices[0];
  return price === price ? 1 : -1;
}
export function fieldWithItself(offer: Offer): PositiveOrZeroNumber {
  return offer.discount === offer.discount ? 1 : -1;
}
export function presentWithAbsent(prices: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  return prices.length === 1 && prices[0] === prices[1] ? -1 : 1;
}
export function fieldWithItselfWrong(offer: Offer): PositiveOrZeroNumber {
  return offer.discount === offer.discount ? -1 : 1;
}
export function presentWithAbsentWrong(prices: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  return prices.length === 1 && prices[0] !== prices[1] ? -1 : 1;
}
export function absentPairWrong(prices: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  return prices[0] === prices[1] && prices.length < 2 ? -1 : 1;
}
