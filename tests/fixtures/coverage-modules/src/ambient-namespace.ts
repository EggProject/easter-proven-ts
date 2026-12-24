import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

declare namespace PriceList {
  function lowest(): PositiveOrZeroNumber;
}
export function price(): PositiveOrZeroNumber {
  return PriceList.lowest();
}
export function priceWrong(): PositiveOrZeroNumber {
  return PriceList.lowest() - 1;
}
