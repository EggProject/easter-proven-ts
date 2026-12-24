import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Offer {
  readonly discount?: PositiveOrZeroNumber;
}
export function discountOf(offer: Offer): PositiveOrZeroNumber {
  return offer.discount === undefined ? 0 : offer.discount;
}
export function discountOfWrong(offer: Offer): PositiveOrZeroNumber {
  return offer.discount === undefined ? -1 : offer.discount;
}
