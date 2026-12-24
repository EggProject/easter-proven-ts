import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

const enum Tier {
  Free = 0,
  Paid = 5,
}
export function paid(): PositiveOrZeroNumber {
  return Tier.Paid;
}
