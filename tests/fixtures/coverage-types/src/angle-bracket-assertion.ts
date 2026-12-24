import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function asserted(amount: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return <PositiveOrZeroNumber>amount;
}
export function assertedWrong(amount: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return <PositiveOrZeroNumber>(amount - 1);
}
