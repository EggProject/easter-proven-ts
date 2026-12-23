import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

// Intentionally wrong: the discount can be larger than the total.
export function applyDiscountUnchecked(total: PositiveOrZeroNumber, discount: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return total - discount;
}
