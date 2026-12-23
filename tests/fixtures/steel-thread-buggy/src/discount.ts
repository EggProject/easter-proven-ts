import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function applyDiscount(
  total: PositiveOrZeroNumber,
  discount: PositiveOrZeroNumber,
): PositiveOrZeroNumber {
  return total - discount;
}
