import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Offer {
  readonly discount?: PositiveOrZeroNumber;
}
export function offered(): Offer {
  const offer: Offer = {};
  Object.setPrototypeOf(offer, { discount: 1 });
  return offer;
}
