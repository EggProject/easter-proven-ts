import type { NonNegative } from "@ts-contracts/types";

// The fix as first written: with Float64 semantics Infinity - Infinity is NaN,
// so this version is still wrong for applyDiscount(Infinity, Infinity).
export function applyDiscount(total: NonNegative, discount: NonNegative): NonNegative {
  return discount > total ? 0 : total - discount;
}
