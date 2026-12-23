import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function discountOf(discount?: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return discount === undefined ? 0 : discount;
}
