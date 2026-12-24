import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function kept(amount: number): PositiveOrZeroNumber {
  switch (true) {
    case Number.isFinite(amount) && amount >= 0:
      return amount;
    default:
      return 0;
  }
}
