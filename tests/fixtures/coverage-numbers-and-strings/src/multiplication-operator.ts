import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function doubled(price: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return Math.min(price, 100) * 2;
}
export function doubledWrong(price: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return price * 2;
}
