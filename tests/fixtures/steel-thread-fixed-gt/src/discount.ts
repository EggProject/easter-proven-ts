import type { NonNegative } from "@easter-proven-ts/types";

// The fix as first written. While NonNegative admitted Infinity this was
// disproved (Infinity - Infinity is NaN); NonNegative is finite, so it proves.
export function applyDiscount(total: NonNegative, discount: NonNegative): NonNegative {
  return discount > total ? 0 : total - discount;
}
