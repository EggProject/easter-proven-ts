import type { NonNegative } from "@easter-proven-ts/types";

export function applyDiscount(total: NonNegative, discount: NonNegative): NonNegative {
  return discount >= total ? 0 : total - discount;
}
