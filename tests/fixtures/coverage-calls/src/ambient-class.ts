import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

declare class PriceList {
  lowest(): PositiveOrZeroNumber;
}
export function price(list: PriceList): PositiveOrZeroNumber {
  return list.lowest();
}
export function priceWrong(list: PriceList): PositiveOrZeroNumber {
  return list.lowest() - 1;
}
