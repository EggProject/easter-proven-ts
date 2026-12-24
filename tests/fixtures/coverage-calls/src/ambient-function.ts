import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

declare function lowestPrice(): PositiveOrZeroNumber;
export function price(): PositiveOrZeroNumber {
  return lowestPrice();
}
export function priceWrong(): PositiveOrZeroNumber {
  return lowestPrice() - 1;
}
