import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

let minimumFee = 5;

export function raiseMinimumFee(): void {
  minimumFee = 10;
}

export function feeOf(amount: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return amount > 100 ? 0 : minimumFee;
}
