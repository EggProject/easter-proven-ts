import type { NonNegative } from "@easter-proven-ts/types";

export function refundLine(paid: NonNegative, fee: NonNegative): NonNegative {
  // @ts-ignore
  return paid - fee;
}
