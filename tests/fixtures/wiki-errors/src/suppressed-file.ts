// @ts-nocheck
import type { NonNegative } from "@easter-proven-ts/types";

export function refundFile(paid: NonNegative, fee: NonNegative): NonNegative {
  return paid - fee;
}
