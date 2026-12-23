import type { NonNegative } from "@easter-proven-ts/types";

export function discountOf(discount: NonNegative | undefined): NonNegative {
  return discount === undefined ? 0 : discount;
}
