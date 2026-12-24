import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Offer {
  readonly discount?: PositiveOrZeroNumber;
}
export function discountOf(offer: Offer): number {
  Object.setPrototypeOf(offer, { discount: -1 });
  return offer.discount === undefined ? 1 : offer.discount;
}
