import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function kept(amount: PositiveOrZeroNumber): PositiveOrZeroNumber {
  switch (amount) {
    case 0:
      return 0;
    default:
      return amount > 0 ? amount : -1;
  }
}
