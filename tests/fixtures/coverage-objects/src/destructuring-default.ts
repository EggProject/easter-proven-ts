import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Offer {
  readonly price?: PositiveOrZeroNumber;
}
export function priceOf(offer: Offer): PositiveOrZeroNumber {
  const { price = 0 } = offer;
  return price;
}
