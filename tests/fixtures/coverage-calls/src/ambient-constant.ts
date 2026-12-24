import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

declare const lowestPrice: PositiveOrZeroNumber;
export function price(): PositiveOrZeroNumber {
  return lowestPrice;
}
