import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Offer {
  discount?: number;
}
export function changed(): PositiveOrZeroNumber {
  const offer: Offer = { discount: 1 };
  Reflect.deleteProperty(offer, "discount");
  return offer.discount === undefined ? 0 : 1;
}
export function changedWrong(): PositiveOrZeroNumber {
  const offer: Offer = { discount: 1 };
  Reflect.deleteProperty(offer, "discount");
  return offer.discount === undefined ? -1 : 1;
}
