import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

// The fix as first written. While PositiveOrZeroNumber admitted Infinity this was
// disproved (Infinity - Infinity is NaN); PositiveOrZeroNumber is finite, so it proves.
export function applyDiscount(total: PositiveOrZeroNumber, discount: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return discount > total ? 0 : total - discount;
}
