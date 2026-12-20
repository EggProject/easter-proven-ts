import type { NonNegative } from "@easter-proven-ts/types";

// Intentionally wrong: the discount can be larger than the total.
export function applyDiscountUnchecked(total: NonNegative, discount: NonNegative): NonNegative {
  return total - discount;
}
