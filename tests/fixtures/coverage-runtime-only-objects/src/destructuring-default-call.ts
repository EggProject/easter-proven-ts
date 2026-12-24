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
