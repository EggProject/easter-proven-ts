import type { NonNegative } from "@easter-proven-ts/types";

export function refund(paid: NonNegative, fee: NonNegative): NonNegative {
  return paid > fee ? paid - fee : 0;
}
