import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function rest(price: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return price > 1 ? price - 1 : 0;
}
export function restWrong(price: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return price - 1;
}
