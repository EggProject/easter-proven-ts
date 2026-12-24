import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Offer {
  discount: number;
}
export function changed(): PositiveOrZeroNumber {
  const offer: Offer = { discount: 1 };
  Reflect.defineProperty(offer, "discount", { value: 2 });
  return offer.discount;
}
export function changedWrong(): PositiveOrZeroNumber {
  const offer: Offer = { discount: 1 };
  Reflect.defineProperty(offer, "discount", { value: -1 });
  return offer.discount;
}
