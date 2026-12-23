import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function fromAny(value: any): PositiveOrZeroNumber {
  const amount: number = value;
  return amount;
}
