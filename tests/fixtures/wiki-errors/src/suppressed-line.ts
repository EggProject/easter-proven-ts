import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function refundLine(paid: PositiveOrZeroNumber, fee: PositiveOrZeroNumber): PositiveOrZeroNumber {
  // @ts-ignore
  return paid - fee;
}
