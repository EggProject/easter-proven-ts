import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function asserted(amount: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return (amount + 1) as PositiveOrZeroNumber;
}

export function assertedWrong(amount: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return (amount - 1) as PositiveOrZeroNumber;
}

export function keptAsNumber(amount: number): number {
  const price = amount as PositiveOrZeroNumber;
  return price;
}
