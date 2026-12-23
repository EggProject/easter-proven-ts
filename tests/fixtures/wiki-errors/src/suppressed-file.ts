// @ts-nocheck
import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function refundFile(paid: PositiveOrZeroNumber, fee: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return paid - fee;
}
