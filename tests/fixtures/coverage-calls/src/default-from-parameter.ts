import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function total(price: PositiveOrZeroNumber, fee: PositiveOrZeroNumber = price): PositiveOrZeroNumber {
  return Math.min(price, fee);
}
export function totalWrong(price: PositiveOrZeroNumber, fee: PositiveOrZeroNumber = price - 1): PositiveOrZeroNumber {
  return Math.min(price, fee);
}
