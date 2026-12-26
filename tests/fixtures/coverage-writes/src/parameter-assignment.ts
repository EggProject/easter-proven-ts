import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function changed(price: number): PositiveOrZeroNumber {
  price = 1;
  return price;
}
export function changedWrong(
  price: PositiveOrZeroNumber,
): PositiveOrZeroNumber {
  price = -1;
  return 1;
}
