import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Offer {
  discount?: PositiveOrZeroNumber;
}
export function removed(offer: Offer): PositiveOrZeroNumber {
  delete offer.discount;
  return offer.discount === undefined ? 0 : offer.discount;
}
export function removedWrong(offer: Offer): PositiveOrZeroNumber {
  delete offer.discount;
  return offer.discount === undefined ? -1 : offer.discount;
}
