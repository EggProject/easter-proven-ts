import type { NonNegative } from "@easter-proven-ts/types";

export function half(amount: NonNegative): NonNegative {
  return amount / 2;
}
