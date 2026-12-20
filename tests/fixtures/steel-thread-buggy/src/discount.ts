import type { NonNegative } from "@ts-contracts/types";

export function applyDiscount(total: NonNegative, discount: NonNegative): NonNegative {
  return total - discount;
}
